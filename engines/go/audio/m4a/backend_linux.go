//go:build cgo && linux

package m4a

func DefaultBackend() Backend { return FFmpeg{} }
