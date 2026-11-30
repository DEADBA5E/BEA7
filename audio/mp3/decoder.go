package mp3

const (
	Done      = -12
	NeedMore  = -10
	NewFormat = -11
	OK        = 0
)

type Decoder interface {
	DecodeFrame() (ret int, pcm []int16)
	Feed(b []byte)
	OpenFeed()
}

type NewDecoder func(rate, channels int) Decoder
