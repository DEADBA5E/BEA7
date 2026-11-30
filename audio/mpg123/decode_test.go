package mpg123_test

import "testing"

type streamCase struct {
	feed    string
	reader  string
	samples int
	stream  stream
}

func TestDecode(t *testing.T) {
	t.Run("streams", func(t *testing.T) {
		streamCases := map[string]streamCase{
			"id3-junk": {
				feed:    "4d1a1b8d7b2a79a5e0c168c2b5f776cafafdb8607fac1cd46a9a02d10bd24092",
				reader:  "c764395f57beffaf6a482284ee8bd1cbe7ada50339f6d9b3c354c96a85c514d6",
				samples: 27648,
				stream:  stream{bitrate: 9, frames: 12, id3: true, layer: 3, mode: 1, seed: 11, version: 1},
			},
			"mpeg1-l1-joint": {
				feed:    "4ccdcf718fd468a8bdaf6a38aedacd997ac62cc78a39e4614d01e480181cee39",
				reader:  "ba61c36dd3703f9a8cce36675bb7391e9a6b1ab917ea00c4a3ebf2d7c50c4fcb",
				samples: 23040,
				stream:  stream{bitrate: 8, frames: 30, layer: 1, mode: 1, rate: 1, seed: 3, version: 1},
			},
			"mpeg1-l1-stereo": {
				feed:    "e32bef9b44f0508b3efff868269df85a783b64dde69d562a3bfa0bbb49561d2c",
				reader:  "2d07a41ae992770085117e9815300bfd0730745883e60b24aaad5e69dfc087ae",
				samples: 23040,
				stream:  stream{bitrate: 12, frames: 30, layer: 1, seed: 2, version: 1},
			},
			"mpeg1-l2-dual": {
				feed:    "96506948e46aa7d115bdfa22ffcf3e6b7cec12fb9af51a916dd1c33cfcaf2874",
				reader:  "baf401e41ac18ee20af521eeb9b516d79fdfa30fc1b04b07548914916e5e174c",
				samples: 27648,
				stream:  stream{bitrate: 10, frames: 12, layer: 2, mode: 2, rate: 2, seed: 5, version: 1},
			},
			"mpeg1-l2-stereo": {
				feed:    "95484ddd9b79252cedebe03a57f2052240478621bf642338ecbb8e07ae94cda5",
				reader:  "1c750785b8b9768ec3fd20813b626b57cdf2e4b1dd1a2ad9c2599eb4b870f6c8",
				samples: 27648,
				stream:  stream{bitrate: 12, frames: 12, layer: 2, seed: 4, version: 1},
			},
			"mpeg1-l3-crc": {
				feed:    "4992ecf6821f389830f8d6109be60ab373c23ef7f0e3af94abc190f9e0f30709",
				reader:  "d9c9bd9fbcd862f0b1be019f807c051e40960405306341a290ebeea06d833270",
				samples: 27648,
				stream:  stream{bitrate: 11, crc: true, frames: 12, layer: 3, mode: 1, rate: 1, seed: 9, version: 1},
			},
			"mpeg1-l3-joint": {
				feed:    "decacb5c3bba0ebe6d2d1120749a56ef61e5786f9a345696f2c1e821d0911c47",
				reader:  "0115575d628292c7e150080579bbee07eb64242e5abce99089702b73fd243e01",
				samples: 27648,
				stream:  stream{bitrate: 9, frames: 12, layer: 3, mode: 1, seed: 7, version: 1},
			},
			"mpeg1-l3-mono": {
				feed:    "cec99403432078fbbecc0662750c71f152a94c5a917c8c884233d0b6ff97a97c",
				reader:  "b51d6c24958d1c9ad71f48338cab2382256be063fa49fdc96e2f6e7c350d569d",
				samples: 13824,
				stream:  stream{bitrate: 5, frames: 12, layer: 3, mode: 3, rate: 2, seed: 8, version: 1},
			},
			"mpeg1-l3-stereo": {
				feed:    "85cec5be32e931e7ccabe82ef65050b8e6d80a6bae0294755901416a8c814384",
				reader:  "a2eb490ec365c96eb327eb6cd31d91b9564cf50ed04beb7524c6c1fb60d41537",
				samples: 27648,
				stream:  stream{bitrate: 14, frames: 12, layer: 3, seed: 6, version: 1},
			},
			"mpeg2-l2-mono": {
				feed:    "f345ff612a97e82080b55d984057d19ff7eba81c48c7be6378264a4085f9008a",
				reader:  "",
				samples: 13824,
				stream:  stream{bitrate: 8, frames: 12, layer: 2, mode: 3, seed: 10, version: 2},
			},
			"mpeg2-l3-joint": {
				feed:    "8ec6139f85ec12aadc8fbcdcfe3c2115412c2b7a81f88a9ae1cea4c98ad484c6",
				reader:  "bc3eca7814b07cead742fb5b18f29cd01833d2c05218857e8ba738d1a6bde463",
				samples: 18432,
				stream:  stream{bitrate: 10, frames: 16, layer: 3, mode: 1, rate: 1, seed: 12, version: 2},
			},
			"mpeg25-l3-mono": {
				feed:    "abcee26425c2bcaabba823db4d75414f4e5a4a88de3539ea2bdc2f472952fa2c",
				reader:  "",
				samples: 9216,
				stream:  stream{bitrate: 6, frames: 16, layer: 3, mode: 3, rate: 2, seed: 13, version: 25},
			},
		}
		for name, tc := range streamCases {
			t.Run(name, func(t *testing.T) {
				s := tc.stream
				data := s.bytes()
				got, samples := feedDigest(data, s.sampleRate(), s.channels())
				if got != tc.feed || samples != tc.samples {
					t.Errorf("feed: got %s (%d samples), want %s (%d)", got, samples, tc.feed, tc.samples)
				}
				got, err := readerDigest(data)
				switch {
				case tc.reader == "" && err == nil:
					t.Errorf("reader: decoded (%s), want no frame table", got)
				case tc.reader != "" && err != nil:
					t.Fatal(err)
				case got != tc.reader:
					t.Errorf("reader: got %s, want %s", got, tc.reader)
				}
			})
		}
	})
}
