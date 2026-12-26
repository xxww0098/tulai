//go:build darwin

package imageedit

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Vision runs entirely on the device. Limit concurrent neural-network requests
// independently of the export pool. Objective-C objects stay inside the pool.
var visionSlots = make(chan struct{}, 2)
var loadVision = sync.OnceValue(func() error {
	for _, name := range []string{"Foundation", "Vision", "CoreVideo"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return err
		}
	}
	return nil
})

func ocClass(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func send(id objc.ID, method string, args ...any) objc.ID {
	return id.Send(objc.RegisterName(method), args...)
}

func visionRequest(src *image.NRGBA, kind string, visit func(objc.ID, objc.ID) error) error {
	if err := loadVision(); err != nil {
		return err
	}
	visionSlots <- struct{}{}
	defer func() { <-visionSlots }()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := send(ocClass("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	if ocClass(kind) == 0 {
		return errors.New("当前系统没有对应的图像识别功能")
	}
	maxSide := 1600
	if kind == "VNRecognizeTextRequest" {
		maxSide = 2600
	}
	data, err := encodeImage(DownscalePreview(src, maxSide), "jpeg", 95)
	if err != nil {
		return err
	}
	ns := send(ocClass("NSData"), "dataWithBytes:length:", &data[0], len(data))
	runtime.KeepAlive(data)
	handler := send(send(ocClass("VNImageRequestHandler"), "alloc"), "initWithData:options:", ns, send(ocClass("NSDictionary"), "dictionary"))
	if handler == 0 {
		return errors.New("图像识别初始化失败")
	}
	defer send(handler, "release")
	req := send(ocClass(kind), "new")
	if req == 0 {
		return errors.New("图像识别请求初始化失败")
	}
	defer send(req, "release")
	if kind == "VNRecognizeTextRequest" {
		// Automatic language selection can mistake short Chinese labels on
		// otherwise Latin packaging for Cyrillic. Keep Chinese first when available.
		languages := send(ocClass("NSMutableArray"), "array")
		var supported objc.ID
		if send(req, "respondsToSelector:", objc.RegisterName("supportedRecognitionLanguagesAndReturnError:")) != 0 {
			supported = send(req, "supportedRecognitionLanguagesAndReturnError:", uintptr(0))
		}
		for _, code := range []string{"zh-Hans", "en-US", "zh-Hant"} {
			language := send(ocClass("NSString"), "stringWithUTF8String:", code)
			if supported == 0 || objc.Send[bool](supported, objc.RegisterName("containsObject:"), language) {
				send(languages, "addObject:", language)
			}
		}
		if send(languages, "count") > 0 {
			send(req, "setRecognitionLanguages:", languages)
		}
	}
	if kind == "VNDetectHumanRectanglesRequest" && send(req, "respondsToSelector:", objc.RegisterName("setUpperBodyOnly:")) != 0 {
		send(req, "setUpperBodyOnly:", false)
	}
	reqs := send(ocClass("NSArray"), "arrayWithObject:", req)
	var failure objc.ID
	if !objc.Send[bool](handler, objc.RegisterName("performRequests:error:"), reqs, &failure) {
		if failure != 0 {
			return fmt.Errorf("图像识别失败: %s", objc.Send[string](send(failure, "localizedDescription"), objc.RegisterName("UTF8String")))
		}
		return errors.New("图像识别失败")
	}
	results := send(req, "results")
	for i := range int(send(results, "count")) {
		if err := visit(send(results, "objectAtIndex:", i), handler); err != nil {
			return err
		}
	}
	return nil
}

type cgRect struct{ X, Y, W, H float64 }
type cgPoint struct{ X, Y float64 }

func visionRect(obj objc.ID) Region {
	b := objc.Send[cgRect](obj, objc.RegisterName("boundingBox"))
	return Region{b.X, 1 - b.Y - b.H, b.W, b.H}
}

func detectPeople(src *image.NRGBA, body bool) ([]person, error) {
	var result []person
	kind := "VNDetectFaceLandmarksRequest"
	if body {
		kind = "VNDetectHumanRectanglesRequest"
	}
	err := visionRequest(src, kind, func(obs, _ objc.ID) error {
		rect := visionRect(obs)
		if rect.W < .015 || rect.H < .015 {
			return nil
		}
		p := person{box: rect, features: map[string]point{}}
		if !body {
			lm := send(obs, "landmarks")
			for _, key := range []string{"leftEye", "rightEye", "outerLips", "nose", "leftEyebrow", "rightEyebrow"} {
				region := send(lm, key)
				n := int(send(region, "pointCount"))
				if n <= 0 || n > 512 {
					continue
				}
				ptr := objc.Send[*cgPoint](region, objc.RegisterName("normalizedPoints"))
				if ptr == nil {
					continue
				}
				var pt point
				for _, v := range unsafe.Slice(ptr, n) {
					pt.x += v.X
					pt.y += 1 - v.Y
				}
				p.features[key] = point{pt.x / float64(n), pt.y / float64(n)}
			}
		}
		result = append(result, p)
		return nil
	})
	return result, err
}

func recognizeText(src *image.NRGBA) ([]textLine, error) {
	var lines []textLine
	err := visionRequest(src, "VNRecognizeTextRequest", func(obs, _ objc.ID) error {
		candidate := send(send(obs, "topCandidates:", 1), "firstObject")
		if candidate != 0 {
			s := objc.Send[string](send(candidate, "string"), objc.RegisterName("UTF8String"))
			if s != "" {
				lines = append(lines, textLine{visionRect(obs), s})
			}
		}
		return nil
	})
	return lines, err
}

func foregroundMask(src *image.NRGBA) (*image.Gray, error) {
	var out *image.Gray
	err := visionRequest(src, "VNGenerateForegroundInstanceMaskRequest", func(obs, handler objc.ID) error {
		instances := send(obs, "allInstances")
		if send(instances, "count") == 0 {
			return nil
		}
		buf := send(obs, "generateScaledMaskForImageForInstances:fromRequestHandler:error:", instances, handler, uintptr(0))
		if buf == 0 {
			return nil
		}
		var release func(objc.ID)
		var lock, unlock func(objc.ID, uintptr) int32
		var stride, width, height, format func(objc.ID) uintptr
		var address func(objc.ID) unsafe.Pointer
		for name, f := range map[string]any{"CFRelease": &release, "CVPixelBufferLockBaseAddress": &lock, "CVPixelBufferUnlockBaseAddress": &unlock,
			"CVPixelBufferGetBytesPerRow": &stride, "CVPixelBufferGetWidth": &width, "CVPixelBufferGetHeight": &height, "CVPixelBufferGetPixelFormatType": &format, "CVPixelBufferGetBaseAddress": &address} {
			purego.RegisterLibFunc(f, purego.RTLD_DEFAULT, name)
		}
		defer release(buf)
		if lock(buf, 1) != 0 {
			return errors.New("无法读取主体蒙版")
		}
		defer unlock(buf, 1)
		w, h, row, fmt := int(width(buf)), int(height(buf)), int(stride(buf)), uint32(format(buf))
		base := address(buf)
		if base == nil || w <= 0 || h <= 0 || w > MaxPixels/h {
			return errors.New("无效的主体蒙版")
		}
		mask := image.NewGray(image.Rect(0, 0, w, h))
		for y := range h {
			srcRow := unsafe.Add(base, row*y)
			p := mask.Pix[y*mask.Stride:][:w]
			switch fmt {
			case 0x4c303038: // kCVPixelFormatType_OneComponent8
				copy(p, unsafe.Slice((*byte)(srcRow), w))
			case 0x4c303066: // kCVPixelFormatType_OneComponent32Float
				for x, v := range unsafe.Slice((*float32)(srcRow), w) {
					p[x] = clampByte(255 * float64(v))
				}
			default:
				return errors.New("无法读取系统蒙版格式")
			}
		}
		out = mask
		return nil
	})
	return out, err
}
