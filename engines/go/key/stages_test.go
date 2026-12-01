package key

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
)

func TestTables(t *testing.T) {
	t.Run("segment-step", func(t *testing.T) {
		for _, tc := range []struct {
			bpm, dur float32
			name     string
			want     int
		}{
			{bpm: 80, dur: 300, name: "slow-long", want: 4},
			{bpm: 80, dur: 200, name: "slow-short", want: 2},
			{bpm: 92, dur: 220, name: "92", want: 4},
			{bpm: 122, dur: 400, name: "house-long", want: 4},
			{bpm: 122, dur: 300, name: "house", want: 2},
			{bpm: 126, dur: 410, name: "126-long", want: 4},
			{bpm: 138, dur: 370, name: "trance-long", want: 4},
			{bpm: 145, dur: 300, name: "145", want: 4},
			{bpm: 160, dur: 170, name: "fast-short", want: 2},
			{bpm: 160, dur: 300, name: "fast", want: 4},
			{bpm: 120, dur: 600, name: "long", want: 4},
			{bpm: 120, dur: 1300, name: "very-long", want: 8},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := segmentStep(tc.bpm, tc.dur); got != tc.want {
					t.Errorf("segmentStep(%v, %v) = %d, want %d", tc.bpm, tc.dur, got, tc.want)
				}
			})
		}
	})
	t.Run("decimation", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			sr, want int
		}{
			{name: "44100", sr: 44100, want: 8},
			{name: "48000", sr: 48000, want: 8},
			{name: "88200", sr: 88200, want: 16},
			{name: "96000", sr: 96000, want: 16},
			{name: "176400", sr: 176400, want: 32},
			{name: "192000", sr: 192000, want: 32},
			{name: "200000", sr: 200000, want: 8},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := Decimation(tc.sr); got != tc.want {
					t.Errorf("Decimation(%d) = %d, want %d", tc.sr, got, tc.want)
				}
			})
		}
	})
	t.Run("name", func(t *testing.T) {
		for _, tc := range []struct {
			code       int
			name, want string
		}{
			{code: 0, name: "a", want: "A"},
			{code: 9, name: "f-sharp", want: "F#"},
			{code: 11, name: "a-flat", want: "Ab"},
			{code: 12, name: "a-minor", want: "Am"},
			{code: 21, name: "f-sharp-minor", want: "F#m"},
			{code: 23, name: "a-flat-minor", want: "Abm"},
			{code: -1, name: "negative", want: "?"},
			{code: 24, name: "too-big", want: "?"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := Name(tc.code); got != tc.want {
					t.Errorf("Name(%d) = %q, want %q", tc.code, got, tc.want)
				}
			})
		}
	})
}

type judgeCase struct {
	bpm                     float32
	flag                    bool
	key, nseg, second, want int
	segs                    [][2]int
}

func readJudgeCases(b []byte, withWant bool) []judgeCase {
	i32 := func(o int) int { return int(int32(binary.LittleEndian.Uint32(b[o:]))) }
	var cs []judgeCase
	for off := 0; off < len(b); {
		c := judgeCase{bpm: math.Float32frombits(binary.LittleEndian.Uint32(b[off+16:])), flag: i32(off+12) != 0,
			key: i32(off), nseg: i32(off + 8), second: i32(off + 4)}
		off += 20
		c.segs = make([][2]int, c.nseg)
		for k := range c.segs {
			c.segs[k] = [2]int{i32(off), i32(off + 4)}
			off += 8
		}
		if withWant {
			c.want = i32(off)
			off += 4
		}
		cs = append(cs, c)
	}
	return cs
}

func checkJudge(t *testing.T, cs []judgeCase) {
	bad := 0
	for i, c := range cs {
		if got := Judge(c.key, c.second, c.nseg, c.flag, c.segs, c.bpm); got != c.want {
			if bad < 10 {
				t.Errorf("case %d (key %d second %d nseg %d flag %v bpm %g): %d, want %d", i, c.key, c.second, c.nseg, c.flag, c.bpm, got, c.want)
			}
			bad++
		}
	}
	if bad > 0 {
		t.Fatalf("%d/%d judge cases differ", bad, len(cs))
	}
}

func TestJudge(t *testing.T) {
	t.Run("subset", func(t *testing.T) {
		for _, name := range []string{"judge.bin"} {
			t.Run(name, func(t *testing.T) {
				b, err := os.ReadFile("testdata/" + name)
				if err != nil {
					t.Fatal(err)
				}
				checkJudge(t, readJudgeCases(b, true))
			})
		}
	})
	t.Run("recorded", func(t *testing.T) {
		if testing.Short() {
			t.Skip("20000 recorded judge cases")
		}
		for _, name := range []string{"judge"} {
			t.Run(name, func(t *testing.T) {
				cb, ob := stageFile(t, "key", name, "cases.bin"), stageFile(t, "key", name, "out.bin")
				cs := readJudgeCases(cb, false)
				if len(cs) != len(ob)/4 {
					t.Fatalf("%d cases, %d outputs", len(cs), len(ob)/4)
				}
				for i := range cs {
					cs[i].want = int(int32(binary.LittleEndian.Uint32(ob[4*i:])))
				}
				checkJudge(t, cs)
			})
		}
	})
}

func TestDecision(t *testing.T) {
	t.Run("wired", func(t *testing.T) {
		for _, tc := range []struct {
			best0, key, second, second0, top, top2 int
			chroma                                 [12]uint32
			id                                     string
			votes                                  []int
		}{
			{best0: 0, chroma: [12]uint32{0x464cfb67, 0x4589b2ad, 0x464bb6dd, 0x4558260c, 0x454ea052, 0x46459c11, 0x457c6d03, 0x46510416, 0x44c2234c, 0x4559bb67, 0x458d1adf, 0x45114ba8}, id: "110014017", key: 19, second: 0, second0: 19, top: 19, top2: 12, votes: []int{19, 19, 12, 12, 14, 19, 19, 19, 19, 14, 14, 14}},
			{best0: 15, chroma: [12]uint32{0x449411f0, 0x43c71b3e, 0x4551b1e6, 0x45d2ac87, 0x4420f471, 0x43c28c28, 0x44041e05, 0x44c73f34, 0x44f64ef4, 0x449e934c, 0x44e72ba2, 0x43da5d4d}, id: "15495181", key: 3, second: 15, second0: 3, top: 3, top2: 8, votes: []int{8, 3, 3, 3}},
			{best0: 3, chroma: [12]uint32{0x464620ea, 0x456359f6, 0x476a6dc9, 0x471eba76, 0x4509d9a0, 0x45e6f171, 0x449ec87b, 0x469e6009, 0x446e446d, 0x45bc7b74, 0x46ab250f, 0x460cbb44}, id: "17765000", key: 19, second: 3, second0: 19, top: 3, top2: 19, votes: []int{19, 19, 19, 10}},
			{best0: 0, chroma: [12]uint32{0x460b02f3, 0x44e8d0f1, 0x45bece04, 0x45156fa8, 0x44e913de, 0x45befa2a, 0x4529ba23, 0x462605c9, 0x45e90aa2, 0x45cf8dc1, 0x4591e672, 0x44b878e5}, id: "186220684", key: 12, second: 0, second0: 12, top: 12, top2: 19, votes: []int{12, 12, 17, 19, 19, 19, 19, 19, 19, 14, 17, 17}},
			{best0: 3, chroma: [12]uint32{0x484c251e, 0x462427fb, 0x45ca714c, 0x46f2e225, 0x44e6264c, 0x459fbc7c, 0x452f273a, 0x46ce6ec8, 0x45bab892, 0x4580e68d, 0x46928ec5, 0x46de88ab}, id: "209453219", key: 12, second: 3, second0: 12, top: 12, top2: 8, votes: []int{12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 12}},
			{best0: 10, chroma: [12]uint32{0x45bc0126, 0x45879fe1, 0x45e6b92f, 0x450c0543, 0x44f49657, 0x459984c9, 0x451f8e84, 0x45b0411d, 0x4541400c, 0x459c3ae6, 0x45c5fd01, 0x45654a94}, id: "230060979", key: 19, second: 10, second0: 19, top: 19, top2: 10, votes: []int{19, 19, 10, 10, 14, 14, 14}},
			{best0: 17, chroma: [12]uint32{0x47ba7720, 0x461cea16, 0x46a39c70, 0x4773e0ce, 0x47134b6e, 0x4842debb, 0x470c8bb0, 0x46984d4d, 0x46ac2842, 0x474ec98b, 0x46c80573, 0x46974a35}, id: "241389004", key: 5, second: 17, second0: 5, top: 5, top2: 17, votes: []int{17, 17, 17, 17, 17, 17}},
			{best0: 8, chroma: [12]uint32{0x460951be, 0x450fbd5a, 0x454e0849, 0x450db114, 0x45073f03, 0x456e5516, 0x458548f3, 0x45943e54, 0x45b1f8e3, 0x45977e5e, 0x458ea7f3, 0x45d77d2f}, id: "258455905", key: 12, second: 8, second0: 12, top: 0, top2: 17, votes: []int{20, 12, 23, 23, 12, 12}},
			{best0: 2, chroma: [12]uint32{0x44c0b8ea, 0x44fbff43, 0x4621d40a, 0x4513be40, 0x46264482, 0x4518c137, 0x45cabd3b, 0x44c49e76, 0x447513ea, 0x4607ef42, 0x45025354, 0x45d3964e}, id: "2905472", key: 2, second: 2, second0: 16, top: 23, top2: 2, votes: []int{16, 23, 2, 2, 16, 2}},
			{best0: 16, chroma: [12]uint32{0x443ba883, 0x4408c295, 0x4475787d, 0x430933fc, 0x44ac1ecc, 0x4437c3a4, 0x42ea5f5a, 0x44a8b4fb, 0x428e4eeb, 0x433bb891, 0x42ea74e4, 0x431f3326}, id: "3151758", key: 0, second: 16, second0: 0, top: 0, top2: 21, votes: []int{0, 14}},
			{best0: 19, chroma: [12]uint32{0x46dce8b8, 0x45029918, 0x45abebcf, 0x4611b0a1, 0x449e53b9, 0x460f661e, 0x45316ace, 0x4727d7fc, 0x45cdbecb, 0x45170e3f, 0x46f296d9, 0x45b4094f}, id: "64852368", key: 12, second: 19, second0: 3, top: 12, top2: 3, votes: []int{12, 12, 12, 19, 19, 19, 19, 19, 19, 12, 12, 12, 12}},
			{best0: 18, chroma: [12]uint32{0x44c11ef4, 0x452570b1, 0x451e5ee2, 0x44dd0c35, 0x4569c460, 0x451344fa, 0x461180ce, 0x44ffcd5c, 0x447f229e, 0x44eca850, 0x44b90d13, 0x453ff6a9}, id: "69443345", key: 18, second: 18, second0: 23, top: 23, top2: 18, votes: []int{18, 16, 18, 16, 18}},
			{best0: 11, chroma: [12]uint32{0x45913ff2, 0x44f75751, 0x454997b3, 0x44355942, 0x4489f32a, 0x44626056, 0x45b97aab, 0x44b8ab16, 0x4430b75b, 0x45672aca, 0x451f200a, 0x46ab110d}, id: "72790926", key: 23, second: 11, second0: 23, top: 23, top2: 2, votes: []int{23, 23, 23, 23, 23, 23, 23, 23, 23, 23, 23, 23, 23, 23}},
			{best0: 15, chroma: [12]uint32{0x441e3ff1, 0x4493638a, 0x447c94c1, 0x45c83c37, 0x447fb9ef, 0x43c63ed0, 0x44aac951, 0x444afbdf, 0x45e64edd, 0x443773e5, 0x4497c002, 0x4406ebd5}, id: "75837571", key: 20, second: 15, second0: 20, top: 15, top2: 20, votes: []int{20, 20, 20, 20, 20, 20}},
			{best0: 9, chroma: [12]uint32{0x449dee06, 0x44eecec6, 0x4458b7e1, 0x443e1423, 0x44232b5b, 0x446f1a28, 0x44527a50, 0x44976ab8, 0x44b099e6, 0x44b2546b, 0x45000c7b, 0x44a092db}, id: "76160460", key: 22, second: 9, second0: 22, top: 22, top2: 1, votes: []int{6, 22, 22, 19, 1}},
			{best0: 20, chroma: [12]uint32{0x45554a04, 0x46109b02, 0x44c61c50, 0x446d5dff, 0x448208fe, 0x45245ed3, 0x4581f83f, 0x451a09e2, 0x461f3f4e, 0x459cc781, 0x455ccaf3, 0x466c25d9}, id: "79570927", key: 23, second: 20, second0: 23, top: 13, top2: 18, votes: []int{23}},
		} {
			t.Run(tc.id, func(t *testing.T) {
				var ch [12]float32
				for i, b := range tc.chroma {
					ch[i] = math.Float32frombits(b)
				}
				g := globalDecision(ch, false, tables1)
				if g.best0 != tc.best0 || g.second0 != tc.second0 || g.top != tc.top || g.top2 != tc.top2 {
					t.Fatalf("best0 second0 top top2 %d %d %d %d, want %d %d %d %d", g.best0, g.second0, g.top, g.top2, tc.best0, tc.second0, tc.top, tc.top2)
				}
				if key, second := arbitrate(g, tc.votes); key != tc.key || second != tc.second {
					t.Errorf("key, second %d %d, want %d %d", key, second, tc.key, tc.second)
				}
			})
		}
	})
}
