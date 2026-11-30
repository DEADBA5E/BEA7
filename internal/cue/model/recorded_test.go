package model

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/beattest"
)

func sameBits(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }

type cnnCase struct{ features, name string }

type xgbCase struct{ name, out string }

var taps = []string{"84", "88", "92", "96", "100", "104", "108", "112", "116", "120", "124"}

func openApp(t *testing.T) *Models {
	t.Helper()
	p, err := assets.Open()
	if err != nil {
		t.Skipf("no rekordbox assets: %v", err)
	}
	m, err := Open(p.FS, Dir)
	if err != nil {
		t.Skipf("no cue models in %s: %v", p.Source, err)
	}
	return m
}

func refDir(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(append([]string{beattest.Dir(t, "RB_STAGES", "stages"), "cue", "models"}, parts...)...)
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no recorded ONNX Runtime outputs in %s (set RB_STAGES to the directory holding cue/models)", dir)
	}
	return dir
}

func recordedNames(t *testing.T, kind string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(refDir(t), "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string][]any
	_ = json.Unmarshal(b, &meta)
	var names []string
	for _, n := range meta[kind] {
		if s, ok := n.(string); ok {
			names = append(names, s)
		}
	}
	if len(names) == 0 {
		t.Fatalf("no %s cases in meta.json", kind)
	}
	return names
}

func readF32(t *testing.T, p string) []float32 {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	o := make([]float32, len(b)/4)
	for i := range o {
		o[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return o
}

func readF64(t *testing.T, p string) []float64 {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	o := make([]float64, len(b)/8)
	for i := range o {
		o[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[8*i:]))
	}
	return o
}

func TestRecorded(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the app's networks on every recorded ONNX Runtime case")
	}
	m := openApp(t)
	t.Run("taps", func(t *testing.T) {
		cnnCases := []cnnCase{
			{features: "15d3eafe9a8b1e4fe687de3a112a45ffa7647ae51dd7dff15d4404ecd5919ccc", name: "w110014017_0"},
			{features: "d6de33b5a1f77cd9ce1ff1d238f9a74bca8aa4c97a96ff3c2a4cf5d1e3bb6332", name: "w110014017_6"},
			{features: "f42d2c2b22311b9f36b22e6e1babe894669f3fbc1653f1377ef61db4b3456b51", name: "w110014017_12"},
			{features: "49e7bf421d8aec1c8115f60e8b1d5ad9724f8202947fbe7b2aa31f450c161725", name: "w15495181_0"},
			{features: "c9e2dab60f126ca6557d821f9b7cfa58d852477d2ef485f7a126b6b2d60bf214", name: "w15495181_5"},
			{features: "04b58d2acd42daa7f695d908160e1b68245bbad071c261ad1b624df19f744fe3", name: "w15495181_10"},
			{features: "a082010714dd2495a5f2d0700e569b5e45b9f02133c2c747cb0f6036c1bfbbb6", name: "w17765000_0"},
			{features: "e9d41a64f0300a5adfb238da96547f8df2cafa0aaabeadd12e33c09fd254833e", name: "w17765000_12"},
			{features: "43de0a08142bce5562fb6062100797a0ee3d3f5d6b01421c336bb3255328c52f", name: "w17765000_24"},
			{features: "323fd2673ee4646c29b50ac8dd8658c647065246deeba790ae84ae6431b3817d", name: "w186220684_0"},
			{features: "cd4bd1da163598cc3599ee6ab0e83bfff2530492367998e16a6f43d23ffe8345", name: "w186220684_7"},
			{features: "a10ccd950b5a2ac647b294fd7c3d1cd74cbacb45a31a28c88099fd5fa2af4125", name: "w186220684_13"},
			{features: "cd02eeb4e25eb40cdde7ae62de14657061378a5ac441e4345b8318bc0937f955", name: "w209453219_0"},
			{features: "d61438ab337ee96cb89ff69d96b39ef92a63c7f2b29db8bf7f3320723cb5bf61", name: "w209453219_6"},
			{features: "bec6df26157a0600b3565b329728fae0785bbd9c435acae2560db721f6b9b723", name: "w209453219_11"},
			{features: "508d8dc1b90fd5d50d536e58c96e3b983c34c6801771f86cc1a3cc6cf7c0bbcc", name: "w230060979_0"},
			{features: "0ea496276d96d206a8a938d869eed7e10de27a6d76d15df1aa3943bfb979f42f", name: "w230060979_3"},
			{features: "820333bb988238d12c59b9b4f25ef403c508094decb6a70bddcedb0d937b849e", name: "w230060979_6"},
			{features: "0a8687bba00826b039447f90428b33e981bc46c5a2dad8be34caf0b09b967649", name: "w241389004_0"},
			{features: "1b690f596f8757119a8e0113fcfadb951dcc57ab56cf4f44a6cc43b8620aeb99", name: "w241389004_9"},
			{features: "0b79bbfa9c430a1ded36f7ce605a4c2b73e7af8de3af6e0567a8dc1638ba0b5f", name: "w241389004_17"},
			{features: "7ffb2011668ea06843cbc5a2e272fb926109bff4a047a2aad2973d53d1f6507b", name: "w258455905_0"},
			{features: "6a9b2b753fd3b298567e506f22be1655a6478845a68393d27d169c27749e6878", name: "w258455905_7"},
			{features: "4b54b91f408624d4d01f7a4974a2988098d9638340f2ee56fce3fab6848eacc0", name: "w258455905_14"},
			{features: "2e87f0023ef24e008e305af59a221e6fadda0fcdd984e7eb325fda683116468e", name: "w2905472_0"},
			{features: "149c7114b3c22dcb203a4085a075a621b69184c08497f8a943f52b14a5d7481d", name: "w2905472_9"},
			{features: "dcb0606001f5b3f14fd65ed5ac9c9debd272d8521134c171006f47fb6dc950ef", name: "w2905472_17"},
			{features: "effc7ca419021ab6aed0b77a39b7e4bff6b0aa1fb90d35d27e43e58c00edc442", name: "w3151758_0"},
			{features: "1374f5ccd85b370553ac4893332db222a8a504ba421b07b69233ccce5b19de35", name: "w3151758_5"},
			{features: "2e1480c9bd136a8d8ffd95cf799df4d6b2d61d4b525c354f1e6751956402989c", name: "w3151758_10"},
			{features: "186ce996ed8d55ec8ca70d971b840e131fcd1c24192795d521172d0819d6990d", name: "w64852368_0"},
			{features: "77fb83fd1170f2bb582ff7fef2359132ecf55bbae979c226403a21b1f80e00a8", name: "w64852368_9"},
			{features: "0b2e6a1533cd9d64eb4799027c7abbf9d56ad9fe61fbd107fa0f7c732cf8f032", name: "w64852368_17"},
			{features: "2ff01de391f816f0c7967bb81503778d01f9ade76689a05d46273ccb1501144e", name: "w69443345_0"},
			{features: "94cfa0580b1680b3e11b8712dc739af42bb8de175d8febcea54a9c56e1c177d8", name: "w69443345_5"},
			{features: "bd3a00f9c8d05bb95f43c3d0b92ee2b03265285f99e5e438a4863cdc16348b70", name: "w69443345_9"},
			{features: "4685909b44a4d2c7c0200f7ecb8f09da2f504514da7bd771b8c92f99fc428517", name: "w72790926_0"},
			{features: "43b4d3432c750675ba1a62a10ab3df1d4e2b543369269da7a0920d175c5ef654", name: "w72790926_5"},
			{features: "fd0312a44ebc793e6e9262f5c38ef427bd44233f20509886c488efd81f122f7f", name: "w72790926_10"},
			{features: "15632d96169cb7c4fcd5ab8eeb6ef914521f52e2fdbd2e371f8f18d2af1a6747", name: "w75837571_0"},
			{features: "9bf06e7ac48126214cbad3e97f7d22cee3e9a5aa5a78b430e421f3cdfe7b7090", name: "w75837571_3"},
			{features: "7e434a28e214f1862b36d24d931b9af6582a7fd0511daf074fdf77c5cfeea842", name: "w75837571_6"},
			{features: "749e150252bcbfeb5018c4328266f24ae4ed660c40f5ae486381c020e6fdaab1", name: "w76160460_0"},
			{features: "98d8d7ffa6107fce1107089dd3ca67c74b628ffa69e17dae2abf50a9dccaf239", name: "w76160460_3"},
			{features: "a7cfc8baef24c3c9245289d311ad3c0dfd6fd89bf86804cf2c66037a57094eac", name: "w76160460_5"},
			{features: "d81c423755f3e1004b723b8ca0da467700bc9f91bfffe19688564768d1b19ff0", name: "w79570927_0"},
			{features: "88f1704a314be415b290051918a1a13331da229e3be4b794dbb4e670146bbcf2", name: "w79570927_7"},
			{features: "5e31dec1245bcef4998d7dc04b6fd10029bedf3e27db004fe08cbf64b1e386ff", name: "w79570927_14"},
			{features: "070e8813bb3337a34de2a62f7c98dc4c66529692a90f6f267a6d218d92ae5b27", name: "noise1"},
			{features: "3f4c53ba6e4f4f5f3940c3194a571923fccacb80adfe150e38dedffba73dab41", name: "noise2"},
			{features: "b80da53e0ec805f8407e2ac61c05e376adc97cc6a28106377c1dc45bf920985f", name: "noise4"},
			{features: "cdca94dde13b1fec46d669754818d895e2d5d54d007a9659def39b4fa4ff3f39", name: "noise6"},
			{features: "c93ef50f558cdef0569946d461271df685eeee125e11559d6fc68feb93b58b7c", name: "gauss6"},
			{features: "411cc09cdf35cc57f92132208f15c0f6c48ee8f3d34b5d2336ce255ed0ed753e", name: "silence2"},
			{features: "90d4e97c30431a5596abc43727938269c88b4fda30368db4268b89d4634c86a1", name: "tiny6"},
			{features: "411cc09cdf35cc57f92132208f15c0f6c48ee8f3d34b5d2336ce255ed0ed753e", name: "subnormal2"},
			{features: "b179ac83c041186eb2b2291cbac5c39bcb7fe5fd354138be68b542452df85507", name: "big2"},
			{features: "338fd8eb04e1034e19420604ff012d4d4a7d831fae23b6c27e7636a76916bc90", name: "q16_6"},
			{features: "c593b975d6825cc8fe254bbe3909ffee49eaf83e9f7dcb3afb8fda6f2de58ae1", name: "sweep6"},
			{features: "715866a23eb15c64d18acdf24b68dc6abc919f0fc3fe6f80ea96b520fd1bab35", name: "square6"},
			{features: "925c6405b44b35f3304fd7c38a447a9ab8e965d993b37db4c8a38b9de21ff6e5", name: "clicks6"},
			{features: "228fa39943bb3e059c61a4c7164179cc785afc6e12a274c132fbb98acf697be2", name: "dc2"},
			{features: "e8220d8051f6a373fa669fc32ad91bc17be8e2f6f5b4cf2b82c2f89d26af838f", name: "nan2"},
			{features: "07411021e8acf3a55b0c190dc7195fe181c511a067a2be3f3537ff6d1b063580", name: "inf2"},
		}
		for _, tc := range cnnCases {
			t.Run(tc.name, func(t *testing.T) {
				d := refDir(t, "cnn", tc.name)
				got := map[string][]float32{}
				c := *m.CNN
				c.DOP = DefaultDOP
				feat, err := c.Features(readF32(t, filepath.Join(d, "in.f32")), func(name string, rows int, data []float32) { got[name] = data })
				if err != nil {
					t.Fatal(err)
				}
				if digest32(feat) != tc.features {
					t.Errorf("features differ from ONNX Runtime 1.18.0 (%s)", digest32(feat))
				}
				for _, tp := range taps {
					tf := filepath.Join(d, "tap_"+tp+".f32")
					if _, err := os.Stat(tf); err != nil {
						continue
					}
					if want := readF32(t, tf); !slices.EqualFunc(got[tp], want, sameBits) {
						t.Errorf("MaxPool output %s differs", tp)
					}
				}
			})
		}
	})
	t.Run("threads", func(t *testing.T) {
		for _, tc := range []struct {
			dop  int
			name string
		}{
			{dop: DefaultDOP, name: "0"}, {dop: 1, name: "1"}, {dop: 2, name: "2"}, {dop: 4, name: "4"},
			{dop: 8, name: "8"}, {dop: 12, name: "12"}, {dop: 16, name: "16"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := *m.CNN
				c.DOP = tc.dop
				for _, name := range recordedNames(t, "cnn") {
					d := refDir(t, "cnn", name)
					feat, err := c.Features(readF32(t, filepath.Join(d, "in.f32")), nil)
					if err != nil {
						t.Fatal(err)
					}
					if want := readF32(t, filepath.Join(d, "feat_t"+tc.name+".f32")); !slices.EqualFunc(feat, want, sameBits) {
						t.Errorf("%s: features differ from ONNX Runtime with %s intra-op threads", name, tc.name)
					}
				}
			})
		}
	})
	t.Run("xgb", func(t *testing.T) {
		xgbCases := []xgbCase{
			{name: "mix1", out: "a880f4551c8753749b97fb9af941ae434cf717d7032c7068c3aab6e04b7a19aa"},
			{name: "mix2", out: "6154872fea01dc00fc7813238c4d4fb4cfb209854f0b6f69bd82b019c59dfd89"},
			{name: "mix13", out: "c2f151f070ec872b8969262dbcc4e5675a7e89235215dfae8aa627cf7d29f081"},
			{name: "mix49", out: "06b7ad82fe9a535df4a6c6b74e651be7e5a6e787ea5f15944ad50d36482ecbfe"},
			{name: "mix50", out: "97b43f4c45bb2d450a5fcbd3ce42e5f577d8b211cedd17bf6e07bdf346d748f2"},
			{name: "mix51", out: "e28f4779117e28ea01ab97b8d0bdbd898da18be4707eab30c72b7b88a641ac51"},
			{name: "mix64", out: "230640871de692e57909fa74580e66a973c538ec187854788c8426da73c6eb54"},
			{name: "mix127", out: "69d6edc23c9681ecdfe052d4733dea5a2bbf7ebf3dba95c3923f08d5db5b47e9"},
			{name: "mix128", out: "f8bda05d99264d5cbac92ba0512e15bc131371705f1971cf2b63de7fd79de7b1"},
			{name: "mix129", out: "66949bbe392b924c8c08aa5537cf1b963c1483b7b54866f280e04dc3225ec8d0"},
			{name: "mix200", out: "8b0e11b45794705b64b88cf338342db149cb1359ed60006ee08ae1b710683142"},
			{name: "mix300", out: "f869cabb718f837ffaba709c56b6e545898ba835323c778e3dd576eecb997bc5"},
			{name: "thr1", out: "c891a3c258ba89d2091df4061e0857c0149181f8f90156bc3a50346c731c1faa"},
			{name: "thr30", out: "0d995ab8521573fb8a74e49d0086a6983c9b012b0d9af81f00a6c79437cc4902"},
			{name: "thr51", out: "c4bcce31766657439432e262fd5bcdd0fd9f9505652b12c87450a195d8a1a3e5"},
			{name: "thr150", out: "1f826de56971620cd71f77b96c9128c83f0d50907ef308253b8d1a085b2aa5be"},
			{name: "nan20", out: "c8692f651b1945139a7b1eef2285d5d167d0bdf9d98eceaeab38e0e9ef56bc28"},
			{name: "nan60", out: "76f1987c338304b92323650a1aa25bebda8a4244020f3da13fbba1b45b2997b1"},
			{name: "corpus", out: "044d07a831daf33fab782f174a6707e78e52906e03c7cff07550051e37a54a5e"},
		}
		const width = 3085
		for _, tc := range xgbCases {
			t.Run(tc.name, func(t *testing.T) {
				d := refDir(t, "xgb", tc.name)
				x := readF64(t, filepath.Join(d, "in.f64"))
				for _, th := range []struct {
					dop  int
					name string
				}{{DefaultDOP, "0"}, {1, "1"}, {2, "2"}, {4, "4"}, {8, "8"}, {12, "12"}, {16, "16"}} {
					tr := *m.Tree
					tr.DOP = th.dop
					y, err := tr.Predict(x, len(x)/width, width)
					if err != nil {
						t.Fatal(err)
					}
					want := readF32(t, filepath.Join(d, "out_t"+th.name+".f32"))
					if th.name == "0" && digest32(want) != tc.out {
						t.Fatalf("out_t0.f32 is not the recorded ONNX Runtime output")
					}
					if digest32(y) != digest32(want) {
						t.Errorf("threads %s: outputs differ from ONNX Runtime", th.name)
					}
				}
			})
		}
	})
}
