package wikipedia

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseArtistInfoboxChineseBand(t *testing.T) {
	sample := `{{Infobox musical artist
| name            = 万能青年旅店
| background      = group_or_band
| alias           = The Nico、万青（非官方）
| nationality     = {{PRC}}
| genre           = {{hlist|[[另类摇滚]]|[[独立摇滚]]|[[民谣摇滚]]|[[前卫摇滚]]}}
| instrument      = 爵士鼓、小号、贝斯、吉他
| origin          = [[中华人民共和国]][[河北省]][[石家庄市]]
| years_active    = 1996年至今
| label           = 郊眠寺<ref>来源</ref>
| current_members = * [[董亚千]]（主唱/吉他/曼陀铃）
* [[姬赓]]（贝斯）
* [[史立]]（小号/长笛/次中音号）
| past_members    = * 冯江（鼓）
* 杨旭（萨克斯/单簧管）
}}`
	box := ParseArtistInfobox(sample)
	require.NotNil(t, box)
	require.Equal(t, "乐队", box.Type)
	require.Equal(t, []string{"The Nico、万青（非官方）"}, box.Aliases)
	require.Equal(t, "中华人民共和国", box.Nationality)
	require.Equal(t, "中华人民共和国河北省石家庄市", box.Origin)
	require.Equal(t, []string{"另类摇滚", "独立摇滚", "民谣摇滚", "前卫摇滚"}, box.Genres)
	require.Equal(t, []string{"爵士鼓", "小号", "贝斯", "吉他"}, box.Instruments)
	require.Equal(t, "1996年至今", box.YearsActive)
	require.Equal(t, []string{"郊眠寺"}, box.Labels)
	require.Equal(t, []string{"董亚千（主唱/吉他/曼陀铃）", "姬赓（贝斯）", "史立（小号/长笛/次中音号）"}, box.CurrentMembers)
	require.Equal(t, []string{"冯江（鼓）", "杨旭（萨克斯/单簧管）"}, box.PastMembers)
}

func TestParseArtistInfoboxChineseSoloArtist(t *testing.T) {
	sample := `{{藝人
| 類型 = 男歌手
| 姓名 = 李志
| 暱稱 = 逼哥、南京市民李先生
| 國籍 = {{PRC}}
| 出生地點 = 江苏省金坛县
| 音樂類型 = [[民謠]]、[[搖滾樂]]
| 演奏樂器 = [[吉他]]
| 唱片公司 = 口袋唱片（2004年—2007年）<br />太合麦田（2018年—）
}}`
	box := ParseArtistInfobox(sample)
	require.NotNil(t, box)
	require.Equal(t, "男歌手", box.Type)
	require.Equal(t, []string{"逼哥", "南京市民李先生"}, box.Aliases)
	require.Equal(t, "中华人民共和国", box.Nationality)
	require.Equal(t, "江苏省金坛县", box.Origin)
	require.Equal(t, []string{"民謠", "搖滾樂"}, box.Genres)
	require.Equal(t, []string{"吉他"}, box.Instruments)
	require.Equal(t, []string{"口袋唱片（2004年—2007年）", "太合麦田（2018年—）"}, box.Labels)
}

func TestParseArtistInfoboxNestedModule(t *testing.T) {
	sample := `{{藝人
| 類型 = 男歌手
| birth_place = 美國印第安納州加里
| module1 = {{Infobox musical artist
  | embed = yes
  | genre = {{hlist|[[流行音乐|流行]]|[[灵魂乐|灵魂]]|[[节奏布鲁斯]]}}
  | instrument = 声乐<!-- comment -->、键盘、钢琴、吉他、贝斯、鼓
  | years_active = 1964—2009
  | label = {{hlist|[[摩城唱片|摩城]]|[[史诗唱片|史诗]]|[[索尼音乐|索尼]]}}
  }}
| module2 = {{Listen|embed=yes|type=speech|filename=example.ogg}}
}}`
	box := ParseArtistInfobox(sample)
	require.NotNil(t, box)
	require.Equal(t, "男歌手", box.Type)
	require.Equal(t, "美國印第安納州加里", box.Origin)
	require.Equal(t, []string{"流行", "灵魂", "节奏布鲁斯"}, box.Genres)
	require.Equal(t, []string{"声乐", "键盘", "钢琴", "吉他", "贝斯", "鼓"}, box.Instruments)
	require.Equal(t, "1964—2009", box.YearsActive)
	require.Equal(t, []string{"摩城", "史诗", "索尼"}, box.Labels)
}

func TestFetchInfoboxEndpoint(t *testing.T) {
	srv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "/w/api.php", r.URL.Path)
				require.Equal(t, "parse", r.URL.Query().Get("action"))
				require.Equal(t, "zh-cn", r.URL.Query().Get("variant"))
				_, _ = w.Write([]byte(`{"parse":{"wikitext":{"*":"{{Infobox musical artist\n| background = group_or_band\n| origin = [[石家庄市]]\n| years_active = 1996年至今\n| label = 郊眠寺\n}}"}}}`))
			},
		),
	)
	defer srv.Close()

	client := NewClientWithEndpoints(srv.URL, srv.URL, srv.Client())
	box, err := client.FetchInfobox(t.Context(), "zh", "万能青年旅店")
	require.NoError(t, err)
	require.Equal(t, "乐队", box.Type)
	require.Equal(t, "石家庄市", box.Origin)
	require.Equal(t, "1996年至今", box.YearsActive)
	require.Equal(t, []string{"郊眠寺"}, box.Labels)
}
