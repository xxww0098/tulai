package imageedit

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"math"
	"sort"
	"strings"
)

// A one-page PDF uses the encoded JPEG directly as its image stream. The xref
// offsets must refer to the finished bytes (including the binary image).
func encodePDF(img *image.NRGBA, quality int) ([]byte, error) {
	jpg, err := encodeImage(img, "jpeg", quality)
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	scale := min(1., 14400/float64(max(w, h)))
	size := fmt.Sprintf("%.3f %.3f", float64(w)*scale, float64(h)*scale)
	content := fmt.Sprintf("q %.3f 0 0 %.3f 0 0 cm /Picture Do Q\n", float64(w)*scale, float64(h)*scale)
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	var offsets []int
	obj := func(s string, stream []byte) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n<< %s", len(offsets), s)
		if stream != nil {
			fmt.Fprintf(&b, " /Length %d >>\nstream\n", len(stream))
			b.Write(stream)
			b.WriteString("\nendstream")
		} else {
			b.WriteString(" >>")
		}
		b.WriteString("\nendobj\n")
	}
	obj("/Type /Catalog /Pages 2 0 R", nil)
	obj("/Type /Pages /Count 1 /Kids [3 0 R]", nil)
	obj("/Type /Page /Parent 2 0 R /MediaBox [0 0 "+size+"] /Resources << /XObject << /Picture 4 0 R >> >> /Contents 5 0 R", nil)
	obj(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode", w, h), jpg)
	obj("", []byte(content))
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Root 1 0 R /Size %d >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, start)
	return b.Bytes(), nil
}

type textLine struct {
	region Region
	text   string
}

func recognizedRows(lines []textLine) [][]string {
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].region.Y < lines[j].region.Y })
	var rows [][]string
	for len(lines) > 0 {
		top := lines[0].region
		end := 1
		for end < len(lines) && math.Abs(lines[end].region.Y-top.Y) < max(.003, top.H*.55) {
			end++
		}
		group := lines[:end]
		sort.SliceStable(group, func(i, j int) bool { return group[i].region.X < group[j].region.X })
		var row []string
		for _, line := range group {
			if s := strings.TrimSpace(line.text); s != "" {
				row = append(row, s)
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
		lines = lines[end:]
	}
	return rows
}

func officeDocument(img *image.NRGBA, rows [][]string, format string) ([]byte, error) {
	const xmlns = "http://schemas.openxmlformats.org/"
	const rels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	const typ = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="png" ContentType="image/png"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`
	const office = "application/vnd.openxmlformats-officedocument."
	rel := func(kind, target string) string {
		return rels + `<Relationship Id="rId1" Type="` + xmlns + "officeDocument/2006/relationships/" + kind + `" Target="` + target + `"/></Relationships>`
	}
	over := func(path, mime string) string {
		return `<Override PartName="/` + path + `" ContentType="` + office + mime + `+xml"/>`
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	var err error
	write := func(path, s string) {
		if err != nil {
			return
		}
		f, e := z.Create(path)
		if e != nil {
			err = e
			return
		}
		_, err = f.Write([]byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + s))
	}
	// Use document units (EMU). Constrain the image to the printable page.
	const nsDraw = xmlns + "drawingml/2006/"
	const nsRel = xmlns + "officeDocument/2006/relationships"
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	scale := min(9525.0, 5486400.0/w, 7772400.0/h)
	size := fmt.Sprintf(`cx="%d" cy="%d"`, int(w*scale), int(h*scale))
	picture := func(prefix string) string {
		return `<` + prefix + `:pic><` + prefix + `:nvPicPr><` + prefix + `:cNvPr id="1" name="批处理图片"/><` + prefix + `:cNvPicPr><a:picLocks noChangeAspect="1"/></` + prefix + `:cNvPicPr></` + prefix + `:nvPicPr>` +
			`<` + prefix + `:blipFill><a:blip r:embed="rId1"/><a:stretch><a:fillRect/></a:stretch></` + prefix + `:blipFill>` +
			`<` + prefix + `:spPr><a:xfrm><a:off x="0" y="0"/><a:ext ` + size + `/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></` + prefix + `:spPr></` + prefix + `:pic>`
	}
	var doc strings.Builder
	media := "word/media/image.png"
	if format == "docx" {
		main := "word/document.xml"
		write("[Content_Types].xml", typ+over(main, "wordprocessingml.document.main")+"</Types>")
		write("_rels/.rels", rel("officeDocument", main))
		write("word/_rels/document.xml.rels", rel("image", "media/image.png"))
		doc.WriteString(`<w:document xmlns:w="` + xmlns + `wordprocessingml/2006/main" xmlns:r="` + nsRel + `" xmlns:wp="` + nsDraw + `wordprocessingDrawing" xmlns:a="` + nsDraw + `main" xmlns:pic="` + nsDraw + `picture"><w:body>`)
		doc.WriteString(`<w:p><w:r><w:drawing><wp:inline><wp:extent ` + size + `/><wp:docPr id="1" name="批处理图片"/><a:graphic><a:graphicData uri="` + nsDraw + `picture">` + picture("pic") + `</a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`)
		for _, row := range rows {
			doc.WriteString(`<w:p><w:r><w:t xml:space="preserve">`)
			_ = xml.EscapeText(&doc, []byte(strings.Join(row, "    ")))
			doc.WriteString("</w:t></w:r></w:p>")
		}
		doc.WriteString("</w:body></w:document>")
		write(main, doc.String())
	} else {
		media = "xl/media/image.png"
		drawing := "xl/drawings/drawing1.xml"
		main, sheet := "xl/workbook.xml", "xl/worksheets/sheet1.xml"
		write("[Content_Types].xml", typ+over(main, "spreadsheetml.sheet.main")+over(sheet, "spreadsheetml.worksheet")+over(drawing, "drawing")+"</Types>")
		write("_rels/.rels", rel("officeDocument", main))
		write("xl/_rels/workbook.xml.rels", rel("worksheet", "worksheets/sheet1.xml"))
		write(main, `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="图片转换" sheetId="1" r:id="rId1"/></sheets></workbook>`)
		write("xl/worksheets/_rels/sheet1.xml.rels", rel("drawing", "../drawings/drawing1.xml"))
		write("xl/drawings/_rels/drawing1.xml.rels", rel("image", "../media/image.png"))
		anchor := fmt.Sprintf(`<xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>`, len(rows))
		write(drawing, `<xdr:wsDr xmlns:xdr="`+nsDraw+`spreadsheetDrawing" xmlns:r="`+nsRel+`" xmlns:a="`+nsDraw+`main"><xdr:oneCellAnchor>`+anchor+`<xdr:ext `+size+`/>`+picture("xdr")+`<xdr:clientData/></xdr:oneCellAnchor></xdr:wsDr>`)
		doc.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + nsRel + `"><cols><col min="1" max="256" width="26" customWidth="1"/></cols><sheetData>`)
		for _, row := range rows {
			doc.WriteString("<row>")
			for _, cell := range row {
				// Treat even values starting with '=' as text, never as formulas.
				doc.WriteString(`<c t="inlineStr"><is><t xml:space="preserve">`)
				_ = xml.EscapeText(&doc, []byte(cell))
				doc.WriteString("</t></is></c>")
			}
			doc.WriteString("</row>")
		}
		doc.WriteString(`</sheetData><drawing r:id="rId1"/></worksheet>`)
		write(sheet, doc.String())
	}
	if err != nil {
		return nil, err
	}
	entry, err := z.CreateHeader(&zip.FileHeader{Name: media, Method: zip.Store})
	if err != nil {
		return nil, err
	}
	if err = png.Encode(entry, img); err != nil {
		return nil, err
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
