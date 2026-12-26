//go:build !darwin

package imageedit

import (
	"errors"
	"image"
)

func detectPeople(*image.NRGBA, bool) ([]person, error) {
	return nil, errors.New("本机不支持人像识别，请使用服务商精修")
}
func recognizeText(*image.NRGBA) ([]textLine, error) {
	return nil, errors.New("本机不支持文字识别")
}
func foregroundMask(*image.NRGBA) (*image.Gray, error) { return nil, nil }
