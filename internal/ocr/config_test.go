package ocr

import "testing"

func TestCacheKeyUsesOnlyActiveReader(t *testing.T) {
	c := Config{Engine: "tesseract", Languages: "pol+eng"}
	key := c.CacheKey("source", 1)
	c.LocalURL, c.LayoutModel = "http://localhost:8006", "layout"
	if c.CacheKey("source", 1) != key {
		t.Fatal("inactive settings invalidated local Tesseract results")
	}
	c.Languages = "pol"
	if c.CacheKey("source", 1) == key {
		t.Fatal("language change did not invalidate Tesseract result")
	}
	c.Engine = "local"
	key = c.CacheKey("source", 1)
	c.LayoutModel = "layout-v2"
	if c.CacheKey("source", 1) == key {
		t.Fatal("local layout model change did not invalidate result")
	}
}
