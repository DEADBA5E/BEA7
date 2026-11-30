package beatnet

import "testing"

func TestSynth(t *testing.T) {
	if testing.Short() {
		t.Skip("runs both models on 19 synthetic signals of up to 60 s at five thread counts")
	}
	t.Run("model7", func(t *testing.T) {
		m := loadModel(t, "model7")
		for _, tc := range []struct {
			name    string
			signal  synthSignal
			threads int
			want    string
		}{
			{name: "t1-noise_441", signal: synthSignal{kind: "noise", n: 441}, threads: 1, want: "dba88747d0e0d072a2f6f4b96568cffb5ad5efb505a59a325a77d8c010ba11a1"},
			{name: "t1-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 1, want: "044a383833635d5feed87ccf6812daa80000da9f7169f9bd5d9454ddfe404655"},
			{name: "t1-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 1, want: "056f619e292fd0d23009a6347772532ea375c3165e3385211ecfe6474566b854"},
			{name: "t1-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 1, want: "2849ab2dacbaadc32514cc7498bb8c45feeaf16b325e7de372f121b9541a80b8"},
			{name: "t1-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 1, want: "fe327f52b46dd4bb7a3b14c6b27e3265e53dc974be35f255fba470357071164a"},
			{name: "t1-noise_600123", signal: synthSignal{kind: "noise", n: 600123}, threads: 1, want: "50ac6b9dd828066272717271f7626bd0b2ee09d6ffa14bbe3775f1fd8d5c96ed"},
			{name: "t1-noise_1938311", signal: synthSignal{kind: "noise", n: 1938311}, threads: 1, want: "4335ac868c445e84eaaff03b20378d8d1e161547d098c800c8638d237289d76c"},
			{name: "t1-noise_2645999", signal: synthSignal{kind: "noise", n: 2645999}, threads: 1, want: "2b8eb4790904c48ce0387a8151951265f3b5d74df45f85d9013986285b11e348"},
			{name: "t1-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 1, want: "4ae1e8ab392e8e051fb3645898c656dc99b99442a418bee379212c3a60a807a2"},
			{name: "t1-noise_2646001", signal: synthSignal{kind: "noise", n: 2646001}, threads: 1, want: "e8ebeb0d628541109332f512f11e3f5712d403756c3423230699fc556aa2e1fe"},
			{name: "t1-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 1, want: "faa61dcb2108638bed2aac9eb5477affc5c9a81d6018aefbcfa0ce32064cdba0"},
			{name: "t1-silence_60s", signal: synthSignal{kind: "silence", n: 60 * 44100}, threads: 1, want: "2967797dc50861117616b4dda86871146e79456404be16c9d8d812119bf72e0c"},
			{name: "t1-clicks_30s", signal: synthSignal{kind: "clicks", n: 30 * 44100}, threads: 1, want: "9ad79c75dafbe46e7792ada6850d995232e8a3d080717cd75cb50e045f9c2774"},
			{name: "t1-sweep_45s", signal: synthSignal{kind: "sweep", n: 45 * 44100}, threads: 1, want: "0320bf4fbc9079dbdb5e4c5a3665f9778f3aead8c56c1dc0c066e80857af2d1d"},
			{name: "t1-square_60s", signal: synthSignal{kind: "square", n: 60 * 44100}, threads: 1, want: "dcf766f7945288f46091ea492622b5f48c6d87bcb7623cac75a95d0c0b5007dd"},
			{name: "t1-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 1, want: "400bb8846097e8f02f5390f20a1b942d36faa8e4d0a0aafcbf5599ab4b96cd39"},
			{name: "t1-denormal_5s", signal: synthSignal{kind: "denormal", n: 5 * 44100}, threads: 1, want: "2351207375d5bfb679b0f79cde0767d606644a9a022df5362a27ec9dbfea27a4"},
			{name: "t1-loud_10s", signal: synthSignal{kind: "loud", n: 10 * 44100}, threads: 1, want: "75af30dd200cc40dd0118174a1de8d3b3e23feeda21df08c7a4d8d304ece3a07"},
			{name: "t1-quant_60s", signal: synthSignal{kind: "quant", n: 60 * 44100}, threads: 1, want: "a1b0ea936e36de2ea1ff858f39cb1a0f80d04da1899a0ffa9ad47722314b15b9"},
			{name: "t2-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 2, want: "044a383833635d5feed87ccf6812daa80000da9f7169f9bd5d9454ddfe404655"},
			{name: "t2-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 2, want: "2aac4a33b10ed89ffb40954f47dcf3c683463a58af82265f609bad8f0fed07c5"},
			{name: "t2-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 2, want: "917f7263167ab507b23707a26f5e4897ea5ff49c51b08f39c1f9f8458c6efc44"},
			{name: "t2-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 2, want: "93e8fabe46a4d544fe3255e10b2fc8fcb1139e07bca9a6fc0c7f4816f8d1e8f6"},
			{name: "t2-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 2, want: "2a39bb9e023b69a07dbd740e8dbd2c48e756b0833c302b2c505c537902a6ea48"},
			{name: "t2-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 2, want: "faa61dcb2108638bed2aac9eb5477affc5c9a81d6018aefbcfa0ce32064cdba0"},
			{name: "t2-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 2, want: "400bb8846097e8f02f5390f20a1b942d36faa8e4d0a0aafcbf5599ab4b96cd39"},
			{name: "t4-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 4, want: "fdf00376ab0af9bb85952e7e0d18350baf4a857a6b955ef712418005b2bf6e63"},
			{name: "t4-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 4, want: "a0fd2d95af7545700c3d75c788ade75718e3f284da57f7e9ab9670bedc211c9b"},
			{name: "t4-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 4, want: "b5877899c41d9b8c959a2bdb51da1a0fb389fc5603dd0d6656b50018788aae27"},
			{name: "t4-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 4, want: "70fa1e8c66a0b662d7e1f54978be9b8a209a2505ffbc8cd59c94247514eb6ed7"},
			{name: "t4-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 4, want: "2a39bb9e023b69a07dbd740e8dbd2c48e756b0833c302b2c505c537902a6ea48"},
			{name: "t4-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 4, want: "faa61dcb2108638bed2aac9eb5477affc5c9a81d6018aefbcfa0ce32064cdba0"},
			{name: "t4-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 4, want: "400bb8846097e8f02f5390f20a1b942d36faa8e4d0a0aafcbf5599ab4b96cd39"},
			{name: "t12-noise_441", signal: synthSignal{kind: "noise", n: 441}, threads: 12, want: "255ccc1e7ffbb28bd4f9b8256d1b0297aa7a705fc33e03240ae3b36b683b4395"},
			{name: "t12-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 12, want: "f612bb61321f452d90980ef6326b6a0e3dea0b2761800301aec58878a5138769"},
			{name: "t12-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 12, want: "99bc35a00c1b5464f0a325a05345b7431c2d3b37c22ab60904a575a72dbbd678"},
			{name: "t12-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 12, want: "0df0d4caa9952088493c62b911214e405fbcc88946a4dd1d4acc8663ae7478b7"},
			{name: "t12-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 12, want: "ae96746e16524c7249ec5103dcb42352a03767f96cbd35a818dcc4ff60260691"},
			{name: "t12-noise_600123", signal: synthSignal{kind: "noise", n: 600123}, threads: 12, want: "1502b7678d218d17455096b6ca8fedbf10f5ae0a515534069cd1e046896a06a8"},
			{name: "t12-noise_1938311", signal: synthSignal{kind: "noise", n: 1938311}, threads: 12, want: "0739ef6e13be23b1d51c398715a1690565e127758d47af7542cd1954a246aeac"},
			{name: "t12-noise_2645999", signal: synthSignal{kind: "noise", n: 2645999}, threads: 12, want: "df73ec69519ed73f3ef90ded27a96feebb9014941888cdc306d691f4bcabc159"},
			{name: "t12-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 12, want: "2a39bb9e023b69a07dbd740e8dbd2c48e756b0833c302b2c505c537902a6ea48"},
			{name: "t12-noise_2646001", signal: synthSignal{kind: "noise", n: 2646001}, threads: 12, want: "21af888c0c56e46d61714fb6f26077260386f1862936bf9fdc12baaf7932655c"},
			{name: "t12-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 12, want: "faa61dcb2108638bed2aac9eb5477affc5c9a81d6018aefbcfa0ce32064cdba0"},
			{name: "t12-silence_60s", signal: synthSignal{kind: "silence", n: 60 * 44100}, threads: 12, want: "eb3c30fe6b844d8d7b6a45f7533e534bcc85566c4bf95cfe4fbf742903c24102"},
			{name: "t12-clicks_30s", signal: synthSignal{kind: "clicks", n: 30 * 44100}, threads: 12, want: "74bba8934d126a6e45d9720d6021ef2f0aaf98f7121e96502578f4bd8447f40c"},
			{name: "t12-sweep_45s", signal: synthSignal{kind: "sweep", n: 45 * 44100}, threads: 12, want: "ade6986d7a85aede9c16971fdfa024a9c28aefb1948c945611c863a69970d114"},
			{name: "t12-square_60s", signal: synthSignal{kind: "square", n: 60 * 44100}, threads: 12, want: "fec4706c8e2908b4558ecc57980d59616450a54e0d871a688cf140cb3fcc3ac5"},
			{name: "t12-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 12, want: "400bb8846097e8f02f5390f20a1b942d36faa8e4d0a0aafcbf5599ab4b96cd39"},
			{name: "t12-denormal_5s", signal: synthSignal{kind: "denormal", n: 5 * 44100}, threads: 12, want: "2351207375d5bfb679b0f79cde0767d606644a9a022df5362a27ec9dbfea27a4"},
			{name: "t12-loud_10s", signal: synthSignal{kind: "loud", n: 10 * 44100}, threads: 12, want: "0459bb571b01e13094f114bf986640fdc7f2e5fe6b77fad8fa8a5e7ec6edd3c0"},
			{name: "t12-quant_60s", signal: synthSignal{kind: "quant", n: 60 * 44100}, threads: 12, want: "7e6d3aa0734fd115b832e012b529cb689abe2dc081c94af0fd5fb2c83b67b0f1"},
			{name: "t32-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 32, want: "f612bb61321f452d90980ef6326b6a0e3dea0b2761800301aec58878a5138769"},
			{name: "t32-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 32, want: "99bc35a00c1b5464f0a325a05345b7431c2d3b37c22ab60904a575a72dbbd678"},
			{name: "t32-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 32, want: "7a908c32dce3ac1029540ce4db2d7ddfc780319dc1956d7088dc4a1ff2bb6095"},
			{name: "t32-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 32, want: "db119e6801e8ea24c466eb5506dba5c025a84ea3c167121339a36ca5e2836fa9"},
			{name: "t32-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 32, want: "2a39bb9e023b69a07dbd740e8dbd2c48e756b0833c302b2c505c537902a6ea48"},
			{name: "t32-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 32, want: "faa61dcb2108638bed2aac9eb5477affc5c9a81d6018aefbcfa0ce32064cdba0"},
			{name: "t32-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 32, want: "400bb8846097e8f02f5390f20a1b942d36faa8e4d0a0aafcbf5599ab4b96cd39"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkRun(t, m, tc.threads, synth(tc.signal), tc.want) })
		}
	})
	t.Run("model8", func(t *testing.T) {
		m := loadModel(t, "model8")
		for _, tc := range []struct {
			name    string
			signal  synthSignal
			threads int
			want    string
		}{
			{name: "t1-noise_441", signal: synthSignal{kind: "noise", n: 441}, threads: 1, want: "1e939884661413b214efabc817267f29e33b30b8bf70b100859ad9d454876591"},
			{name: "t1-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 1, want: "4a4ab9ee1c2faf4bda6a7dece1894e7deac5839a05aa6663588e94fe69429e2e"},
			{name: "t1-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 1, want: "2b4a26c0d220e9f33aaa970276947e6569fdc7e496d9c919abf393bd791c560a"},
			{name: "t1-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 1, want: "5da94bca7d7e6ae9b69b27d31a30de7cf50cc94729f301b0b3f5a127da755f27"},
			{name: "t1-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 1, want: "00102f5794acbefcfd350c5ba1e6341bc757e24c694f7bc40f4ca0626bf78a5c"},
			{name: "t1-noise_600123", signal: synthSignal{kind: "noise", n: 600123}, threads: 1, want: "1a9d5395a831982a914b476e3e37e592eda8d9b1dece94dc7bf438e12f6ef9b3"},
			{name: "t1-noise_1938311", signal: synthSignal{kind: "noise", n: 1938311}, threads: 1, want: "340f601f57b714d9b22eb4c97ccaad169b55050dd2ecc959fc2b0ee79e9fcb1f"},
			{name: "t1-noise_2645999", signal: synthSignal{kind: "noise", n: 2645999}, threads: 1, want: "6fe368154939fe05bace81046a2732b65281ecb0712bcafccd18210e392b556a"},
			{name: "t1-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 1, want: "530e1e8028aea7df9fe052fdaf555718859892833707cf1e9c2fd1f6f6e79387"},
			{name: "t1-noise_2646001", signal: synthSignal{kind: "noise", n: 2646001}, threads: 1, want: "796ee15fa649738d0afbd1f9d64cf7a5e2d84fdf88a9a204c820fde433c8fb82"},
			{name: "t1-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 1, want: "618dcb1aaf787637444b6c0ef3b630f322b72e04f91e2c6693bec279c3717db8"},
			{name: "t1-silence_60s", signal: synthSignal{kind: "silence", n: 60 * 44100}, threads: 1, want: "bc5ff0f1622dc640a5b3ea00497cfdff7c1cbc739a9775ca8065064984910732"},
			{name: "t1-clicks_30s", signal: synthSignal{kind: "clicks", n: 30 * 44100}, threads: 1, want: "c3d809a82ac259ef4039566e1ef2c6b7f2b322a32c94f1fc06d2362f5b9bf096"},
			{name: "t1-sweep_45s", signal: synthSignal{kind: "sweep", n: 45 * 44100}, threads: 1, want: "433d9ae784bb2ac25c6930690b601e0289931e13fbe512c24e1cbd8bd8467fab"},
			{name: "t1-square_60s", signal: synthSignal{kind: "square", n: 60 * 44100}, threads: 1, want: "e732776e5be0865d6042404a36c3400c4d03b194e37bcc3f74d85368e01228aa"},
			{name: "t1-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 1, want: "e57e740c33bbd349403b502e4e5ac7c4a58aff6049e101747ef92b183a2f4aaf"},
			{name: "t1-denormal_5s", signal: synthSignal{kind: "denormal", n: 5 * 44100}, threads: 1, want: "38cd7a13d14cd71a4a7dd1e1a6db9b8f746f848b211393baf88d6063e1328ee9"},
			{name: "t1-loud_10s", signal: synthSignal{kind: "loud", n: 10 * 44100}, threads: 1, want: "90290533561a9dacb4985449bd553ec40c1bcdcb30deb53a47ec62d35b50a884"},
			{name: "t1-quant_60s", signal: synthSignal{kind: "quant", n: 60 * 44100}, threads: 1, want: "33d0ec66d3bf005f111e18bd7e0e71cf718387c23cd955f7c993b6a2b174d3b0"},
			{name: "t2-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 2, want: "4a4ab9ee1c2faf4bda6a7dece1894e7deac5839a05aa6663588e94fe69429e2e"},
			{name: "t2-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 2, want: "6a27f2e437cc640a8e2f31d6d52642a298720a83d66e8c1eaaac0dd4f8cca7e2"},
			{name: "t2-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 2, want: "0af03dfd51869ba386be5a1e72f5f5f26d50836204743dd491808379a67787c9"},
			{name: "t2-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 2, want: "ff850571369d68b1dade4733cf1353a88c7c3ce1ac03eb91ec2ab8c4b8eb7a00"},
			{name: "t2-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 2, want: "cab892cd3cb49ce0de78c11199145a0209ef725696b2b9081397a1c322d05961"},
			{name: "t2-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 2, want: "618dcb1aaf787637444b6c0ef3b630f322b72e04f91e2c6693bec279c3717db8"},
			{name: "t2-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 2, want: "e57e740c33bbd349403b502e4e5ac7c4a58aff6049e101747ef92b183a2f4aaf"},
			{name: "t4-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 4, want: "4966543e97750f59e1dda90aa63adefc5e5238932c7e781cc35cd81c199c5565"},
			{name: "t4-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 4, want: "a0826370ff576a7f4552b5dca748e2203d5412be6d7cb07664b57e1217387d75"},
			{name: "t4-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 4, want: "b714de0874ec2f5fc081bca4c353b05e03d668ce528d60ac88a248c2b9ed7d70"},
			{name: "t4-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 4, want: "8b0425a1eda366f7e31b2d8b3a018105298e15ea724c3402bf80a3c68352ac15"},
			{name: "t4-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 4, want: "cab892cd3cb49ce0de78c11199145a0209ef725696b2b9081397a1c322d05961"},
			{name: "t4-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 4, want: "618dcb1aaf787637444b6c0ef3b630f322b72e04f91e2c6693bec279c3717db8"},
			{name: "t4-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 4, want: "e57e740c33bbd349403b502e4e5ac7c4a58aff6049e101747ef92b183a2f4aaf"},
			{name: "t12-noise_441", signal: synthSignal{kind: "noise", n: 441}, threads: 12, want: "0d86c9427b768aaeb00cf4098d3dd93693cf1d2b222dfd266ac6b2cb2c632fd5"},
			{name: "t12-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 12, want: "c1c7e432e825f5217ef391692cf62f8faf0bbf85189c94e4af2d174cdae75a54"},
			{name: "t12-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 12, want: "bda424db0c61812db80f370edd8229ab2958563d6c0d7515e2bbfce67ce58a08"},
			{name: "t12-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 12, want: "8e289d44e08fcd4945d2d5a2705cc6ff7ec0dd7eb60441ef883b541cb501d998"},
			{name: "t12-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 12, want: "a82276ecc77ca2476f1f6a5b8c0e01261f35868ff49d6b5592201df4e229b3a2"},
			{name: "t12-noise_600123", signal: synthSignal{kind: "noise", n: 600123}, threads: 12, want: "e2a8638b2c62387e959ed68dc1c4710ea094898c81779581e1d58243014a5b12"},
			{name: "t12-noise_1938311", signal: synthSignal{kind: "noise", n: 1938311}, threads: 12, want: "273cc07c96158cdebd2e6770e600bd1102279360b2c98f6c8e7467c03b8bfe08"},
			{name: "t12-noise_2645999", signal: synthSignal{kind: "noise", n: 2645999}, threads: 12, want: "8fddab15e5748c72b3010cb02a9f37f3aba7190b8e26bdb6877f772e6815c888"},
			{name: "t12-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 12, want: "cab892cd3cb49ce0de78c11199145a0209ef725696b2b9081397a1c322d05961"},
			{name: "t12-noise_2646001", signal: synthSignal{kind: "noise", n: 2646001}, threads: 12, want: "8a42a534db20ed4ee750d81d49e61a1209ee4f0b024a5baf9e63fc6b13dee04b"},
			{name: "t12-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 12, want: "618dcb1aaf787637444b6c0ef3b630f322b72e04f91e2c6693bec279c3717db8"},
			{name: "t12-silence_60s", signal: synthSignal{kind: "silence", n: 60 * 44100}, threads: 12, want: "d2dbfd831a4d36161c8c747869c194e08791af4ea393f435ff4599245eb2a96a"},
			{name: "t12-clicks_30s", signal: synthSignal{kind: "clicks", n: 30 * 44100}, threads: 12, want: "3b5547e725035354485fb998b1c64bbcd931fb0f955efc3408f3cee7d3010569"},
			{name: "t12-sweep_45s", signal: synthSignal{kind: "sweep", n: 45 * 44100}, threads: 12, want: "6903eabb514972383ca1b84da53c1a2ec7977cf2228ab1f0addb3ea02b9ce088"},
			{name: "t12-square_60s", signal: synthSignal{kind: "square", n: 60 * 44100}, threads: 12, want: "96e9580e2a9c78d227d2106746cd592347d5d06b6166fd4e730ed1be08b7371e"},
			{name: "t12-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 12, want: "e57e740c33bbd349403b502e4e5ac7c4a58aff6049e101747ef92b183a2f4aaf"},
			{name: "t12-denormal_5s", signal: synthSignal{kind: "denormal", n: 5 * 44100}, threads: 12, want: "38cd7a13d14cd71a4a7dd1e1a6db9b8f746f848b211393baf88d6063e1328ee9"},
			{name: "t12-loud_10s", signal: synthSignal{kind: "loud", n: 10 * 44100}, threads: 12, want: "ae0505bc488196e4fc3ef8ec464314c52f9a304595ae63ce2bc971ef0ec6df7e"},
			{name: "t12-quant_60s", signal: synthSignal{kind: "quant", n: 60 * 44100}, threads: 12, want: "2ef3110456ac59b5e2f43db7db796b957c7bc23c5f6bc9d6c81887ca279cfe5a"},
			{name: "t32-noise_442", signal: synthSignal{kind: "noise", n: 442}, threads: 32, want: "c1c7e432e825f5217ef391692cf62f8faf0bbf85189c94e4af2d174cdae75a54"},
			{name: "t32-noise_4410", signal: synthSignal{kind: "noise", n: 4410}, threads: 32, want: "bda424db0c61812db80f370edd8229ab2958563d6c0d7515e2bbfce67ce58a08"},
			{name: "t32-noise_44100", signal: synthSignal{kind: "noise", n: 44100}, threads: 32, want: "84df1c21229f7df7978fabb6773b64c3b26c2d30a31329524afa41d86cb71347"},
			{name: "t32-noise_132317", signal: synthSignal{kind: "noise", n: 132317}, threads: 32, want: "4fc82ceda8c4a6631c3c9be7f97318ab7970e0699ac24c27ffd7a2760b68c9c9"},
			{name: "t32-noise_2646000", signal: synthSignal{kind: "noise", n: 2646000}, threads: 32, want: "cab892cd3cb49ce0de78c11199145a0209ef725696b2b9081397a1c322d05961"},
			{name: "t32-silence_7s", signal: synthSignal{kind: "silence", n: 7 * 44100}, threads: 32, want: "618dcb1aaf787637444b6c0ef3b630f322b72e04f91e2c6693bec279c3717db8"},
			{name: "t32-tiny_10s", signal: synthSignal{kind: "tiny", n: 10 * 44100}, threads: 32, want: "e57e740c33bbd349403b502e4e5ac7c4a58aff6049e101747ef92b183a2f4aaf"},
		} {
			t.Run(tc.name, func(t *testing.T) { checkRun(t, m, tc.threads, synth(tc.signal), tc.want) })
		}
	})
}
