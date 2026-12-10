package svc

import "fmt"

// CropSpec 描述矩形區域裁切的座標與尺寸。
type CropSpec struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Requested 回報是否要求進行區域裁切。
func (c CropSpec) Requested() bool {
	return c.Width > 0 || c.Height > 0 || c.X != 0 || c.Y != 0
}

// Validate 檢查裁切參數是否合法。
func (c CropSpec) Validate() error {
	if !c.Requested() {
		return nil
	}
	if c.X < 0 || c.Y < 0 {
		return fmt.Errorf("crop x and y must be >= 0 (got %d, %d)", c.X, c.Y)
	}
	if c.Width <= 0 || c.Height <= 0 {
		return fmt.Errorf("crop width and height must be positive (got %dx%d)", c.Width, c.Height)
	}
	return nil
}

// BoundsFor 驗證裁切區域是否完全落在影像尺寸範圍內。
func (c CropSpec) BoundsFor(imgW, imgH int) error {
	if !c.Requested() {
		return nil
	}
	if c.X+c.Width > imgW || c.Y+c.Height > imgH {
		return fmt.Errorf("crop region (%d,%d)+%dx%d exceeds image dimensions %dx%d",
			c.X, c.Y, c.Width, c.Height, imgW, imgH)
	}
	return nil
}
