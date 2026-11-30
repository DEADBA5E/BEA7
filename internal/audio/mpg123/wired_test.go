package mpg123_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/audio/mp3"
	"github.com/DEADBA5E/DEADBEA7/internal/audio/mpg123"
)

type wiredTrack struct {
	file    string
	pcm     string
	samples int
}

func wiredDir(t *testing.T) string {
	dir := os.Getenv("RB_WIRED")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Downloads", "The_WIRED_CD_Rip_Sample_Mash_Share-2769")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("Wired CD audio not found (set RB_WIRED): %v", err)
	}
	return dir
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes 16 whole tracks")
	}
	dir := wiredDir(t)
	t.Run("reader", func(t *testing.T) {
		wiredTracks := map[string]wiredTrack{
			"Beastie_Boys_-_01_-_Now_Get_Busy":                                              {file: "Beastie_Boys_-_01_-_Now_Get_Busy.mp3", pcm: "f5299eb31b530796a0f009e628e4b8329d18e0c26721fa8d54ca940152c6f46f", samples: 6433920},
			"Chuck_D_-_11_-_No_Meaning_No_feat_Fine_Arts_Militia":                           {file: "Chuck_D_-_11_-_No_Meaning_No_feat_Fine_Arts_Militia.mp3", pcm: "80469e3f3fb89692f70a6a78a75582bc312acc4c74e56a11e0e964987fc30695", samples: 8498304},
			"Cornelius_-_13_-_Wataridori_2":                                                 {file: "Cornelius_-_13_-_Wataridori_2.mp3", pcm: "fc025cba3ca880da16bbb10dd38a253106f5f6e1084de033e969963259f445d1", samples: 18949248},
			"DJ_Danger_Mouse_-_14_-_What_U_Sittin_On_feat_Jemini_Cee_Lo_And_Tha_Alkaholiks": {file: "DJ_Danger_Mouse_-_14_-_What_U_Sittin_On_feat_Jemini_Cee_Lo_And_Tha_Alkaholiks.mp3", pcm: "ef7698e2fbd5dcd9df1b27e1fdeb3503e23eca5aacbb8d9e3e14990f18056f09", samples: 9168768},
			"DJ_Dolores_-_15_-_Oslodum_2004":                                                {file: "DJ_Dolores_-_15_-_Oslodum_2004.mp3", pcm: "c897129c4212ac9bf2430a9bc21dc6adc597e3711e6e5c495c2cb4e7d6a39278", samples: 10593792},
			"Dan_the_Automator_-_07_-_Relaxation_Spa_Treatment":                             {file: "Dan_the_Automator_-_07_-_Relaxation_Spa_Treatment.mp3", pcm: "98617584c3544624678fc35c9a5921cbe7d7388b5db15da810d716ba74effba5", samples: 9045504},
			"David_Byrne_-_02_-_My_Fair_Lady":                                               {file: "David_Byrne_-_02_-_My_Fair_Lady.mp3", pcm: "d54bcd5f2c9b1e41de40ba09e4196c31de6908d4ca38c1b26c879cfc83985d03", samples: 9347328},
			"Gilberto_Gil_-_06_-_Oslodum":                                                   {file: "Gilberto_Gil_-_06_-_Oslodum.mp3", pcm: "046fc1eec8765744657f6a815d0698bb0a778a49a94457b2fd0be4a53b621d5d", samples: 10502784},
			"Le_Tigre_-_09_-_Fake_French":                                                   {file: "Le_Tigre_-_09_-_Fake_French.mp3", pcm: "05dad8736cf93573ed113151777fb594ce44993933c4b2ac75f6896d649761ed", samples: 7613568},
			"Matmos_-_16_-_Action_at_a_Distance":                                            {file: "Matmos_-_16_-_Action_at_a_Distance.mp3", pcm: "9d45bdb749d1ec30a1831238c4ed12d78f012b40b2d344970bcd069c0c7dc605", samples: 7251840},
			"My_Morning_Jacket_-_04_-_One_Big_Holiday":                                      {file: "My_Morning_Jacket_-_04_-_One_Big_Holiday.mp3", pcm: "071aee4cad07cf04bf5466e4ed97d44ff8c403b8099502683af59bd78f06c12e", samples: 14185728},
			"Paul_Westerberg_-_10_-_Looking_Up_in_Heaven":                                   {file: "Paul_Westerberg_-_10_-_Looking_Up_in_Heaven.mp3", pcm: "d11f061e964157f78211d9555160c4b0528bc7dd6082bb974b2d2fc2a815647d", samples: 8469504},
			"Spoon_-_05_-_Revenge":                                                          {file: "Spoon_-_05_-_Revenge.mp3", pcm: "684fc360258bc017a47aea7337ebfe4a677934fd0145d4cfc65f3124cb58f1ca", samples: 6522624},
			"The_Rapture_-_12_-_Sister_Saviour_Blackstrobe_Remix":                           {file: "The_Rapture_-_12_-_Sister_Saviour_Blackstrobe_Remix.mp3", pcm: "49607a18e4b7d4635fbf3b0604c44822f1b686b6aa69afdae0bf2695cedb0576", samples: 18752256},
			"Thievery_Corporation_-_08_-_DC_3000":                                           {file: "Thievery_Corporation_-_08_-_DC_3000.mp3", pcm: "96a9e6d93933e894b871199b21eabe2b565f4436be514376a4f228b73601f7cf", samples: 11799936},
			"Zap_Mama_-_03_-_Wadidyusay":                                                    {file: "Zap_Mama_-_03_-_Wadidyusay.mp3", pcm: "13eaf64b65136765cafdf12484a2534e109c8e06a1009c87386dde6432969a61", samples: 8856576},
		}
		for name, tc := range wiredTracks {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				d, err := mp3.DecodeFile(filepath.Join(dir, tc.file), mpg123.Open)
				if err != nil {
					t.Fatal(err)
				}
				b := make([]byte, 0, 4*len(d.L))
				for i := range d.L {
					l, r := int16(d.L[i]*32768), int16(d.R[i]*32768)
					b = append(b, byte(l), byte(l>>8), byte(r), byte(r>>8))
				}
				sum := sha256.Sum256(b)
				if got := hex.EncodeToString(sum[:]); got != tc.pcm || len(d.L) != tc.samples {
					t.Errorf("PCM sha256 %s (%d samples), want %s (%d)", got, len(d.L), tc.pcm, tc.samples)
				}
			})
		}
	})
}
