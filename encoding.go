package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

type textEncoding string

const (
	utf8Encoding textEncoding = "UTF-8"
	utf8BOM      textEncoding = "UTF-8 BOM"
	gb2312       textEncoding = "GB2312"
	gbk          textEncoding = "GBK"
	gb18030      textEncoding = "GB18030"
	big5         textEncoding = "Big5"
	utf16LE      textEncoding = "UTF-16 LE"
	utf16BE      textEncoding = "UTF-16 BE"
)

var encodings = []textEncoding{utf8Encoding, utf8BOM, gb2312, gbk, gb18030, big5, utf16LE, utf16BE}

func legacyEncoding(enc textEncoding) encoding.Encoding {
	switch enc {
	case gb2312, gbk:
		return simplifiedchinese.GBK
	case gb18030:
		return simplifiedchinese.GB18030
	case big5:
		return traditionalchinese.Big5
	}
	return nil
}

func decodeText(raw []byte, enc textEncoding) (string, error) {
	switch enc {
	case utf8Encoding, utf8BOM:
		// Treat an existing UTF-8 signature as metadata for either UTF-8 choice.
		raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
		if !utf8.Valid(raw) {
			return "", textError("invalidUTF8File")
		}
		return string(raw), nil
	case utf16LE, utf16BE:
		return decodeUTF16(raw, enc)
	}
	codec := legacyEncoding(enc)
	if codec == nil {
		return "", textError("unsupportedEncoding", "encoding", string(enc))
	}
	if enc == gb2312 {
		if err := validateGB2312(raw); err != nil {
			return "", err
		}
	}
	decoded, err := codec.NewDecoder().Bytes(raw)
	if err != nil {
		return "", wrapTextError(err, "decodeFailed", "encoding", string(enc))
	}
	// x/text replaces malformed sequences instead of returning an error.
	// A literal U+FFFD is allowed only if its bytes round-trip exactly.
	if bytes.Contains(decoded, []byte("\ufffd")) {
		roundTrip, err := codec.NewEncoder().Bytes(decoded)
		if err != nil || !bytes.Equal(roundTrip, raw) {
			return "", textError("invalidEncodingBytes", "encoding", string(enc))
		}
	}
	text := string(decoded)
	if enc == gb2312 {
		// GB2312 and GBK differ at these two assigned punctuation positions.
		text = strings.NewReplacer("·", "・", "—", "―").Replace(text)
	}
	return text, nil
}

func encodeText(text string, enc textEncoding, bom bool) ([]byte, error) {
	if !utf8.ValidString(text) {
		return nil, textError("invalidUTF8Text")
	}
	switch enc {
	case utf8Encoding:
		return []byte(text), nil
	case utf8BOM:
		return append([]byte{0xef, 0xbb, 0xbf}, text...), nil
	case utf16LE, utf16BE:
		order := utf16Order(enc)
		out := make([]byte, 0, len(text)*2+2)
		if bom {
			out = order.AppendUint16(out, 0xfeff)
		}
		for _, r := range text {
			if r > 0xffff {
				a, b := utf16.EncodeRune(r)
				out = order.AppendUint16(out, uint16(a))
				out = order.AppendUint16(out, uint16(b))
			} else {
				out = order.AppendUint16(out, uint16(r))
			}
		}
		return out, nil
	}
	codec := legacyEncoding(enc)
	if codec == nil {
		return nil, textError("unsupportedEncoding", "encoding", string(enc))
	}
	if enc == gb2312 {
		if strings.ContainsAny(text, "·—") {
			return nil, textError("gb2312Punctuation")
		}
		text = strings.NewReplacer("・", "·", "―", "—").Replace(text)
	}
	out, err := codec.NewEncoder().Bytes([]byte(text))
	if err != nil {
		for _, r := range text {
			if _, e := codec.NewEncoder().String(string(r)); e != nil {
				return nil, textError("unrepresentableCharacter", "encoding", string(enc),
					"character", fmt.Sprintf("%q", r), "codepoint", fmt.Sprintf("U+%04X", r))
			}
		}
		return nil, wrapTextError(err, "encodeFailed", "encoding", string(enc))
	}
	if enc == gb2312 {
		if err := validateGB2312(out); err != nil {
			return nil, textError("outsideGB2312")
		}
	}
	return out, nil
}

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

func utf16Order(enc textEncoding) byteOrder {
	if enc == utf16BE {
		return binary.BigEndian
	}
	return binary.LittleEndian
}

func decodeUTF16(raw []byte, enc textEncoding) (string, error) {
	order := utf16Order(enc)
	if len(raw)%2 != 0 {
		return "", textError("oddUTF16", "encoding", string(enc))
	}
	if len(raw) >= 2 {
		switch order.Uint16(raw) {
		case 0xfeff:
			raw = raw[2:]
		case 0xfffe:
			return "", textError("wrongBOM", "encoding", string(enc))
		}
	}
	var out strings.Builder
	for i := 0; i < len(raw); i += 2 {
		r := rune(order.Uint16(raw[i:]))
		switch {
		case r >= 0xd800 && r <= 0xdbff:
			if i+3 >= len(raw) {
				return "", textError("incompleteSurrogate", "encoding", string(enc))
			}
			next := rune(order.Uint16(raw[i+2:]))
			if next < 0xdc00 || next > 0xdfff {
				return "", textError("invalidSurrogate", "encoding", string(enc))
			}
			r = utf16.DecodeRune(r, next)
			i += 2
		case r >= 0xdc00 && r <= 0xdfff:
			return "", textError("isolatedSurrogate", "encoding", string(enc))
		}
		out.WriteRune(r)
	}
	return out.String(), nil
}

// GB2312 has 7,445 assigned pairs, including holes in its symbol rows.
// Checking only the A1-F7/A1-FE rectangle would accept GBK extensions.
func validGB2312Pair(a, b byte) bool {
	if b < 0xa1 || b > 0xfe {
		return false
	}
	switch a {
	case 0xa1, 0xa3:
		return true
	case 0xa2:
		return b >= 0xb1 && b <= 0xe2 || b >= 0xe5 && b <= 0xee || b >= 0xf1 && b <= 0xfc
	case 0xa4:
		return b <= 0xf3
	case 0xa5:
		return b <= 0xf6
	case 0xa6:
		return b <= 0xb8 || b >= 0xc1 && b <= 0xd8
	case 0xa7:
		return b <= 0xc1 || b >= 0xd1 && b <= 0xf1
	case 0xa8:
		return b <= 0xba || b >= 0xc5 && b <= 0xe9
	case 0xa9:
		return b >= 0xa4 && b <= 0xef
	case 0xd7:
		return b <= 0xf9
	default:
		return a >= 0xb0 && a <= 0xf7
	}
}

func validateGB2312(raw []byte) error {
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x80 {
			continue
		}
		if i+1 >= len(raw) || !validGB2312Pair(raw[i], raw[i+1]) {
			return textError("invalidGB2312Byte", "offset", i+1)
		}
		i++
	}
	return nil
}

func hasUTF16BOM(raw []byte) bool {
	return bytes.HasPrefix(raw, []byte{0xff, 0xfe}) || bytes.HasPrefix(raw, []byte{0xfe, 0xff})
}

// Detection is deliberately a heuristic for legacy encodings. The UI always
// labels these results as guesses and lets the user reopen from original bytes.
func detectEncoding(raw []byte) (textEncoding, bool, error) {
	switch {
	case bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}):
		return utf8BOM, false, nil
	case bytes.HasPrefix(raw, []byte{0xff, 0xfe}):
		return utf16LE, false, nil
	case bytes.HasPrefix(raw, []byte{0xfe, 0xff}):
		return utf16BE, false, nil
	}
	// BOM-less UTF-16 containing ASCII has a strong alternating NUL pattern.
	if len(raw) >= 4 && len(raw)%2 == 0 {
		var even, odd int
		sample := raw[:min(len(raw), 8192)]
		for i, b := range sample {
			if b == 0 {
				if i%2 == 0 {
					even++
				} else {
					odd++
				}
			}
		}
		if odd > len(sample)/8 && even == 0 {
			return utf16LE, true, nil
		}
		if even > len(sample)/8 && odd == 0 {
			return utf16BE, true, nil
		}
	}
	if utf8.Valid(raw) {
		return utf8Encoding, false, nil
	}
	best, score := textEncoding(""), -1<<30
	for _, enc := range []textEncoding{gb18030, big5} {
		text, err := decodeText(raw, enc)
		if err != nil {
			continue
		}
		n := textScore(text)
		if n > score {
			best, score = enc, n
		}
	}
	if best == "" {
		return "", false, textError("unknownEncoding")
	}
	return best, true, nil
}

func textScore(text string) int {
	const common = "的一是不了人在有我他这這个個们們中来來上大为為和国國地到以说說时時要就出会會可也你对對生能而子那得于於着著下自之年过過发發后後作里裡用道行所然家种種事成方多经經么麼去法学學如都同现現当當没沒动動面起看定天分还還进進好小部其些主样樣理心她本前开開但因只从從想实實日军軍者意无無力它与與长長把机機十民第公此已工使情明性知全三又关關点點正业業外将將两兩高间間由问問很最重并並物手应應战戰向头頭文体體政美相见見被利什二等产產或新己制身果加西斯月话話合回特代内內信表化老给給世位次度门門任常先海通教儿兒原东東声聲提立及比员員解水名真论論处處走义義各入几幾口认認条條平系气氣题題活更别別打女变變四神总總何电電数數安少报報才结結反受目太量再感建务務做接必场場件计計管期市直德资資命山金指克许許统統区區保至队隊形社便空决決治展马馬科司五基眼书書非则則听聽白却卻界达達光放强強即像难難且权權思王象完设設式色路记記南品住告类類求据據程北边邊死张張该該交规規万萬取拉格望觉覺术術领領共确確传傳师師观觀清今切院让讓识識候带帶导導争爭运運笑飞飛风風步改收根干造言联聯持组組每济濟车車亲親极極林服快办辦议議往元英士证證近失转轉夫令准準布始怎呢存未远遠叫台单單影具罗羅字爱愛击擊流备備兵连連调調深商算质質团團集百需价價花党黨华華城石级級整府离離况況亚亞请請技际際约約示复復病息究线線似官火断斷精满滿支视視消越器容照须須九增研写寫称稱企八功吗嗎包片史委乎查轻輕易早曾除农農找装裝广廣显顯吧阿李标標谈談吃图圖念六引历歷首医醫局突专專费費号號尽盡另周较較注语語仅僅考落青随隨选選列武红紅响響虽雖推势勢参參希古众眾构構房半节節土投某案黑维維革划劃敌敵致陈陳律足态態护護七兴興派孩验驗责責营營星够夠章音跟志底站严嚴巴例防族供效续續施留讲講型料终終答紧緊黄黃绝絕奇察母京段依批群项項故按河米围圍江织織害斗雙境客纪紀采举舉杀殺攻父苏蘇密低朝友诉訴止细細愿願千值仍男钱錢破网網热熱助倒育属屬坐帝限船脸臉职職速刻乐樂否刚剛威毛状狀率甚独獨球般普怕弹彈校苦创創假久错錯承印晚兰蘭试試股拿脑腦预預谁誰益阳陽若哪微尼继繼送急血惊驚伤傷素药藥适適波夜省初喜卫衛源食险險待述陆陸习習置居劳勞财財环環排福纳納欢歡雷警获獲模充负負云雲停木游龙龍树樹疑层層冷洲冲衝射略范犯句室异異激汉漢村哈策演简簡卡罪判担擔州静靜退既衣您宗积積余痛检檢差富灵靈协協角占配征修皮挥揮胜勝降阶階审審沉坚堅善妈媽刘劉读讀啊超免压壓银銀买買皇养養怀懷执執副乱亂抗犯追帮幫宣佛岁歲航优優怪香田铁鐵控税稅左右份穿艺藝背阵陣草脚腳概恶惡块塊顿頓敢守酒岛島托央户戶烈洋哥索胡款靠评評版宝寶座释釋景顾顧弟登货貨互付伯慢欧歐换換闻聞危忙核暗姐介坏壞讨討丽麗良序升监監临臨亮露永呼味野架域沙掉括舰艦鱼魚杂雜误誤湾灣吉减減编編楚肯测測败敗屋跑梦夢散温溫困剑劍渐漸封救贵貴枪槍缺楼樓县縣尚毫移娘朋画畫班智亦耳恩短掌恐遗遺固席松秘谢謝鲁魯遇康虑慮幸均销銷钟鐘诗詩藏赶趕剧劇票损損忽巨炮旧舊端探湖录錄叶葉春乡鄉附吸予礼禮港雨呀板庭妇婦归歸睛饭飯额額含顺順输輸摇搖招婚脱脫补補谓謂督毒油疗療旅泽澤材灭滅逐莫笔筆亡鲜鮮词詞圣聖择擇寻尋厂廠睡博勒烟煙授诺諾伦倫岸奥奧唐卖賣俄炸载載洛健堂旁宫宮喝借君禁阴陰园園谋謀宋避抓荣榮姑孙孫逃牙束跳顶頂玉镇鎮雪午练練迫爷爺篇肉嘴馆館遍凡础礎洞卷坦牛宁寧纸紙诸諸训訓私庄莊祖丝絲翻暴森塔默握戏戲隐隱熟骨访訪弱蒙店鬼软軟典欲萨薩伙遭盘盤爸扩擴盖蓋弄雄稳穩忘亿億刺拥擁徒姆杨楊齐齊赛賽趣曲刀床迎冰虚虛玩析窗醒妻透购購替塞努休虎扬揚途侵刑绿綠兄迅套贸貿毕畢唯谷轮輪库庫迹跡尤竞競街促延震弃棄甲伟偉麻川申缓緩潜潛闪閃售灯燈针針哲络絡抵朱埃抱鼓植纯純夏忍页頁杰傑筑築折郑鄭贝貝尊吴吳秀混臣雅振染盛怒舞圆圓搞狂措姓残殘秋培迷诚誠宽寬宇猛摆擺梅毁毀伸摩盟末乃悲拍丁赵趙硬麦麥蒋蔣操耶阻订訂彩抽赞讚魔纷紛沿喊违違妹浪汇匯币幣丰豐蓝藍殊献獻桌啦瓦莱萊援译譯夺奪汽烧燒距裁偏符勇触觸课課敬哭懂墙牆袭襲召罚罰侠俠厅廳拜巧侧側韩韓冒债債曼融惯慣享戴童犹猶乘挂掛奖獎绍紹厚纵縱障讯訊涉彻徹刊丈爆乌烏役描洗玛瑪患妙镜鏡唱烦煩签簽仙彼弗症仿倾傾牌陷鸟鳥轰轟咱菜闭閉奋奮庆慶撤泪淚茶疾缘緣播朗杜奶季丹狗尾仪儀偷奔珠虫蟲驻駐孔宜艾桥橋淡翼恨繁寒伴叹嘆旦愈潮粮糧缩縮罢罷聚径徑恰挑袋灰捕徐珍幕映裂泰隔启啟尖忠累炎暂暫估泛荒偿償横橫拒瑞忆憶孤鼻闹鬧羊呆衡零穷窮舍码碼赫婆魂灾災洪腿胆膽津俗辩辯胸晓曉劲勁贫貧仁偶辑輯邦恢赖賴圈摸仰润潤堆碰艇稍迟遲辆輛废廢净淨凶墙牆暖宿访訪减減版码碼测试測試文本查看编辑編輯打开開保存编码編碼文件日志错误錯誤成功欢迎歡迎"
	frequent := make(map[rune]bool)
	for _, r := range common {
		frequent[r] = true
	}
	score := 0
	for i, r := range text {
		if i >= 64*1024 {
			break
		}
		switch {
		case frequent[r]:
			score += 4
		case unicode.Is(unicode.Han, r):
			score++
		case unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t':
			score -= 20
		case unicode.Is(unicode.Co, r):
			score -= 10
		}
	}
	return score
}
