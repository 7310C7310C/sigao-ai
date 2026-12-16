package render

// BookIntro is a short, human-curated introduction shown on a book page.
type BookIntro struct {
	Background string
	Theme      string
	Structure  string
}

var bookIntros = map[string]BookIntro{
	"genesis": {
		Background: "传统归于梅瑟，汇编以色列的起源与救恩开端。",
		Theme:      "创造、原罪、应许与盟约。",
		Structure:  "1–11章原始史；12–50章圣祖史。",
	},
	"exodus": {
		Background: "梅瑟带领以色列出埃及、在西乃山立约。",
		Theme:      "救赎、逾越、法律与天主临在。",
		Structure:  "1–18章出埃及；19–24章立约；25–40章会幕与训示。",
	},
	"leviticus": {
		Background: "西乃山下颁行的祭祀与圣洁法规。",
		Theme:      "圣洁、赎罪、祭献与伦理。",
		Structure:  "1–16章祭祀与赎罪；17–27章圣洁生活与庆节。",
	},
	"numbers": {
		Background: "旷野四十年漂流与两次人口统计。",
		Theme:      "信从、考验与天主引领。",
		Structure:  "1–10章准备启程；11–25章旷野怨言；26–36章新一代与分地。",
	},
	"deuteronomy": {
		Background: "梅瑟在摩阿布平原的三篇训话。",
		Theme:      "听命、爱与盟约更新。",
		Structure:  "1–4章历史回顾；5–26章法律训诲；27–34章祝福诅咒与梅瑟逝世。",
	},
	"joshua": {
		Background: "若苏厄领以色列进入客纳罕。",
		Theme:      "天主实现应许、圣战与分地。",
		Structure:  "1–12章征服；13–22章分配土地；23–24章临终劝勉与盟约。",
	},
	"judges": {
		Background: "进入客纳罕后部落联盟时期。",
		Theme:      "背信—压迫—呼求—拯救的循环。",
		Structure:  "1–3章概述；4–16章诸民长事迹；17–21章附录乱象。",
	},
	"ruth": {
		Background: "民长时期摩阿布女子卢德归依以色列。",
		Theme:      "忠诚、天佑与救主谱系。",
		Structure:  "四章叙事，从丧亲到波阿次赎业、成为达味祖母。",
	},
	"1-samuel": {
		Background: "君主制度兴起前后的以色列。",
		Theme:      "先知、王权与听命。",
		Structure:  "1–7章撒慕尔；8–15章撒乌耳为王；16–31章达味兴起与撒乌耳败亡。",
	},
	"2-samuel": {
		Background: "达味作王与统一王国。",
		Theme:      "达味之约、罪与惩戒。",
		Structure:  "1–10章王国稳固；11–20章宫廷危机；21–24章附录。",
	},
	"1-kings": {
		Background: "撒罗满继位至北国建立。",
		Theme:      "圣殿、盟约忠诚与先知。",
		Structure:  "1–11章撒罗满；12章分裂；13–22章诸王与厄里亚。",
	},
	"2-kings": {
		Background: "南北两国衰亡至巴比伦充军。",
		Theme:      "先知呼吁与流亡审判。",
		Structure:  "1–17章北国覆灭；18–25章南国诸王与耶路撒冷陷落。",
	},
	"1-chronicles": {
		Background: "充军后重建团体回顾达味王朝。",
		Theme:      "圣殿礼仪与达味之约。",
		Structure:  "1–9章谱系；10–29章达味作王与建殿准备。",
	},
	"2-chronicles": {
		Background: "从撒罗满到充军归回的圣殿史。",
		Theme:      "圣殿、悔改与复兴。",
		Structure:  "1–9章撒罗满建殿；10–36章诸王与重建诏令。",
	},
	"ezra": {
		Background: "波斯时期归回耶路撒冷。",
		Theme:      "重建圣殿、法律与纯正信仰。",
		Structure:  "1–6章归回建殿；7–10章厄斯德拉改革。",
	},
	"nehemiah": {
		Background: "乃赫米雅重建城墙。",
		Theme:      "重建团体、法律更新与祈祷。",
		Structure:  "1–7章城墙工程与名单；8–10章读经立约；11–13章备忘录。",
	},
	"tobit": {
		Background: "充军时期的家庭故事，属智慧叙事。",
		Theme:      "孝道、婚姻、天佑与天使。",
		Structure:  "多俾亚的试炼、撒辣困境、托彼特复明与赞美诗。",
	},
	"judith": {
		Background: "外邦将领敖罗斐乃威胁以色列。",
		Theme:      "信德、勇敢与天主拯救。",
		Structure:  "1–7章危机；8–16章友弟德行动与胜利赞美。",
	},
	"esther": {
		Background: "波斯宫廷中的犹太人危机；含希腊补录。",
		Theme:      "天佑、禁食祈祷与民族得救。",
		Structure:  "宫廷阴谋、艾斯德尔代求、反击与普陵节。",
	},
	"1-maccabees": {
		Background: "安提约古四世迫害与玛加伯家族抗争。",
		Theme:      "忠于法律、圣殿复兴与政治独立。",
		Structure:  "1–2章危机与起事；3–12章战事；13–16章哈斯蒙尼王朝。",
	},
	"2-maccabees": {
		Background: "平行记述玛加伯抗争，强调圣殿与信仰。",
		Theme:      "殉道、祈祷与复活希望。",
		Structure:  "1–9章导言与迫害；10–15章战事与圣殿洁礼。",
	},
	"job": {
		Background: "义人受苦的智慧诗剧。",
		Theme:      "无辜受苦、天主主权与信德。",
		Structure:  "1–2章序幕；3–27章对话；32–37章厄里胡；38–42章天主旨意与结局。",
	},
	"psalms": {
		Background: "以色列祈祷诗集，传统与达味相关。",
		Theme:      "赞美、哀诉、感恩与信靠。",
		Structure:  "150篇分五卷；含哀歌、赞美、智慧、登基等类型。",
	},
	"proverbs": {
		Background: "以色列智慧教导，多归于撒罗满。",
		Theme:      "敬畏上主、智慧与伦理生活。",
		Structure:  "1–9章智慧颂；10–29章箴言集；30–31章亚古尔与贤妇。",
	},
	"ecclesiastes": {
		Background: "智慧文学中的哲思反思。",
		Theme:      "生命的虚妄与在天主内的敬畏。",
		Structure:  "以“虚而又虚”贯穿的观察、反思与劝言。",
	},
	"song-of-songs": {
		Background: "爱情诗集，寓意解经传统并尊为圣经。",
		Theme:      "人间爱情的忠贞与天主之爱。",
		Structure:  "多段男女对唱，描绘相爱、寻找与结合。",
	},
	"wisdom": {
		Background: "希腊化时期亚历山大犹太智慧书。",
		Theme:      "智慧、公义、不朽与偶像批判。",
		Structure:  "1–5章义人命运；6–9章智慧赞；10–19章出埃及史例证。",
	},
	"sirach": {
		Background: "耶路撒冷智者息辣之子耶稣的教导。",
		Theme:      "智慧、敬畏上主、家教与伦理。",
		Structure:  "1–42章智慧与生活格言；44–50章列祖颂；51章祈祷诗。",
	},
	"isaiah": {
		Background: "公元前八世纪先知，兼有后期补充。",
		Theme:      "圣洁、审判、救恩与受苦仆人。",
		Structure:  "1–39章警告审判；40–55章安慰救赎；56–66章末世盼望。",
	},
	"jeremiah": {
		Background: "亡国前后耶路撒冷的先知。",
		Theme:      "悔改、内在盟约与审判中的希望。",
		Structure:  "1–25章早期神谕；26–45章生平与预言；46–52章列国与耶京陷落。",
	},
	"lamentations": {
		Background: "耶路撒冷陷落后的礼仪哀歌。",
		Theme:      "哀痛、悔罪与天主的慈爱。",
		Structure:  "五首哀歌，四首按字母顺序，围绕圣城被毁。",
	},
	"baruch": {
		Background: "充军后归于耶肋米亚秘书的传统。",
		Theme:      "悔改、智慧与安慰。",
		Structure:  "1–3章忏悔祈祷；3–4章智慧赞；4–5章哀歌后的希望；附耶肋米亚书信。",
	},
	"ezekiel": {
		Background: "充军巴比伦的先知、司祭。",
		Theme:      "天主圣洁、审判与重建新心。",
		Structure:  "1–24章审判耶路撒冷；25–32章列国神谕；33–48章复兴与圣殿异象。",
	},
	"daniel": {
		Background: "流亡宫廷故事与默示文学。",
		Theme:      "天主统治历史、忠信与末世希望。",
		Structure:  "1–6章宫廷叙事；7–12章默示异象；含补录三青年歌等。",
	},
	"hosea": {
		Background: "北国先知，以婚姻比喻盟约。",
		Theme:      "不忠与天主不变的爱。",
		Structure:  "1–3章婚姻比喻；4–14章控诉、悔改与复兴。",
	},
	"joel": {
		Background: "蝗灾后的先知劝谕。",
		Theme:      "悔改、上主的日子与圣神倾注。",
		Structure:  "1–2章蝗灾与呼吁；3–4章审判列国与救恩。",
	},
	"amos": {
		Background: "南国先知在北国宣道。",
		Theme:      "社会公义、宗教虚假与审判。",
		Structure:  "1–2章列国与以色列神谕；3–6章责斥；7–9章异象与复兴。",
	},
	"obadiah": {
		Background: "以色列与厄东的冲突。",
		Theme:      "骄傲必败与上主为王。",
		Structure:  "单章先知神谕，宣布厄东受罚与以色列复兴。",
	},
	"jonah": {
		Background: "先知逃往尼尼微的叙事。",
		Theme:      "天主的慈悲与普世救恩。",
		Structure:  "四章：抗命、鱼腹祈祷、宣讲、尼尼微悔改与先知不满。",
	},
	"micah": {
		Background: "南国先知，谴责社会不义。",
		Theme:      "公义、仁慈与谦卑同行天主。",
		Structure:  "1–3章审判；4–5章末世希望；6–7章诉讼与信靠。",
	},
	"nahum": {
		Background: "预言亚述京都尼尼微倾覆。",
		Theme:      "天主公义与压迫者的败亡。",
		Structure:  "三章诗歌，描述天主威严与尼尼微毁灭。",
	},
	"habakkuk": {
		Background: "先知质疑天主为何容忍恶人。",
		Theme:      "信德使人生活、天主公义。",
		Structure:  "1–2章对话与神谕；3章祈祷诗。",
	},
	"zephaniah": {
		Background: "犹大末期约史雅宗教改革前后。",
		Theme:      "上主之日、谦卑与余民希望。",
		Structure:  "1–2章审判；3章耶路撒冷与万民朝拜。",
	},
	"haggai": {
		Background: "充军归回后圣殿重建停滞。",
		Theme:      "重建圣殿与天主临在。",
		Structure:  "两章四篇神谕与建造推进。",
	},
	"zechariah": {
		Background: "与哈盖同时期的先知。",
		Theme:      "圣殿重建、洁净与默西亚希望。",
		Structure:  "1–6章夜视异象；7–8章斋戒训诲；9–14章末世神谕。",
	},
	"malachi": {
		Background: "归回后期的圣殿与司祭问题。",
		Theme:      "盟约忠信、什一与预备主的来临。",
		Structure:  "辩论式六篇神谕，末章论上主之日。",
	},
	"matthew": {
		Background: "犹太基督徒传统，强调耶稣为默西亚、达味之子。",
		Theme:      "天国、法律成全与门徒使命。",
		Structure:  "耶稣诞生与童年；五大训言穿插叙事；受难、复活与派遣。",
	},
	"mark": {
		Background: "耶路撒冷陷落前后，传统与伯多禄的宣讲相关。",
		Theme:      "天主国迫近、受苦仆人默西亚。",
		Structure:  "序曲；加利利事工；往耶路撒冷；受难与空墓。",
	},
	"luke": {
		Background: "归依的外邦医生、保禄同伴。",
		Theme:      "救恩、穷人、罪人、圣神与祈祷。",
		Structure:  "序言；耶稣童年；加利利事工；往耶路撒冷的大旅程；受难复活。",
	},
	"john": {
		Background: "后期犹太与外邦基督徒团体。",
		Theme:      "圣言降生、生命之光、爱与真理。",
		Structure:  "序言；标记之书七征兆与宣讲；光荣之书受难及复活显现。",
	},
	"acts": {
		Background: "路加第二部，记述早期教会扩展。",
		Theme:      "圣神推动、宗徒见证与普世救恩。",
		Structure:  "1–12章耶路撒冷与犹大；13–28章保禄三次传教旅程至罗马。",
	},
	"romans": {
		Background: "保禄致罗马教会，阐明福音。",
		Theme:      "因信成义、犹太人与外邦人合一。",
		Structure:  "1–8章罪与恩宠；9–11章以色列奥秘；12–16章伦理与问安。",
	},
	"1-corinthians": {
		Background: "回应格林多教会分裂与伦理问题。",
		Theme:      "十字架智慧、身体、爱与复活。",
		Structure:  "派系与道德议题；礼仪秩序；爱德颂；复活与捐献。",
	},
	"2-corinthians": {
		Background: "保禄为自己宗徒身份辩护并修补关系。",
		Theme:      "软弱中的力量、十字架与和解。",
		Structure:  "1–7章安慰与辩护；8–9章募捐；10–13章宗徒权柄辩护。",
	},
	"galatians": {
		Background: "回应犹太主义对归依外邦人的压力。",
		Theme:      "福音自由与信德而非法律。",
		Structure:  "1–2章保禄自述；3–4章因信成义；5–6章自由与圣神果实。",
	},
	"ephesians": {
		Background: "保禄传统，论基督与教会的奥迹。",
		Theme:      "在基督内合一、恩赐与伦理。",
		Structure:  "1–3章祝福与救恩奥迹；4–6章新生活、夫妻与属灵争战。",
	},
	"philippians": {
		Background: "保禄在囚中感谢并劝勉斐理伯教会。",
		Theme:      "喜乐、谦卑与效法基督。",
		Structure:  "问候感恩；基督颂；追求目标；劝和与感谢馈赠。",
	},
	"colossians": {
		Background: "回应哲学与礼仪冲击，高举基督。",
		Theme:      "基督超越万物、在祂内成熟。",
		Structure:  "1–2章基督奥迹与警告；3–4章新生活与家庭守则。",
	},
	"1-thessalonians": {
		Background: "保禄最早书信之一，鼓励新社群。",
		Theme:      "信爱望、圣洁与主再来。",
		Structure:  "1–3章感恩与怀念；4–5章劝勉、复活与警醒。",
	},
	"2-thessalonians": {
		Background: "澄清主再来与末世混乱。",
		Theme:      "坚忍、工作与罪恶奥秘。",
		Structure:  "1–3章鼓励、末世秩序与生活劝言。",
	},
	"1-timothy": {
		Background: "保禄致青年牧者弟茂德。",
		Theme:      "教会秩序、纯正教导与监督。",
		Structure:  "1–3章教义与牧职；4–5章异端警告与群体照顾；6章敬虔与嘱咐。",
	},
	"2-timothy": {
		Background: "保禄晚年嘱咐承继者。",
		Theme:      "忠信、圣经与传道的使命。",
		Structure:  "1–2章坚忍与薪传；3–4章末世危险、圣经与保禄遗言。",
	},
	"titus": {
		Background: "保禄委派弟铎整顿克里特教会。",
		Theme:      "恩宠中的善行与教会秩序。",
		Structure:  "1章长老资格；2–3章群体伦理、恩宠与善行。",
	},
	"philemon": {
		Background: "保禄为逃奴敖乃西摩求情。",
		Theme:      "主内兄弟情、和解与爱。",
		Structure:  "一封短笺，夹带问候、代求和承诺。",
	},
	"hebrews": {
		Background: "犹太基督徒的讲道式书信，传统归于保禄。",
		Theme:      "基督大司祭、全备祭献与信德。",
		Structure:  "1–6章基督超越；7–10章大司祭；11章信仰祖先；12–13章坚忍与劝言。",
	},
	"james": {
		Background: "早期教会智慧劝谕，传统与主的兄弟雅各伯相关。",
		Theme:      "信德与善行、节制与公义。",
		Structure:  "1–2章试炼、偏私与信行；3–5章舌头、智慧、财富与祈祷。",
	},
	"1-peter": {
		Background: "鼓励小亚细亚受苦基督徒。",
		Theme:      "希望、圣洁与受苦见证。",
		Structure:  "1–2章救恩与圣洁；3–5章家庭、受苦与牧职劝言。",
	},
	"2-peter": {
		Background: "回应假教师与末世怀疑。",
		Theme:      "真知识、天主应许与警醒。",
		Structure:  "1章德行；2章假教师；3章主的日子与耐心。",
	},
	"1-john": {
		Background: "回应团体分裂与错误基督论。",
		Theme:      "光明、爱、真理与永生。",
		Structure:  "三篇讲道式循环，信、爱、真理的标记。",
	},
	"2-john": {
		Background: "致蒙选夫人及其子女的短笺。",
		Theme:      "在爱中持守真理。",
		Structure:  "问候、劝戒相爱、拒绝异端、结语。",
	},
	"3-john": {
		Background: "致加约的短笺，涉及接待传教士。",
		Theme:      "款待、友爱与真理。",
		Structure:  "问候、称赞加约、警告狄约特勒、举荐德默特留。",
	},
	"jude": {
		Background: "警告混入团体的不虔与放荡。",
		Theme:      "维护信仰、辨别与坚忍。",
		Structure:  "引言与旧约例证、斥责假教师、劝勉与赞颂。",
	},
	"revelation": {
		Background: "小亚细亚教会迫害中的若望异象。",
		Theme:      "基督得胜、历史审判与新耶路撒冷。",
		Structure:  "1–3章七教会信；4–5章宝座与羔羊；6–18章七印吹号碗；19–22章终局新天新地。",
	},
}

// BookIntroFor returns the curated introduction for a book slug.
func BookIntroFor(slug string) *BookIntro {
	if intro, ok := bookIntros[slug]; ok {
		return &intro
	}
	return nil
}
