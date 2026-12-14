import { humanizeIdentifier } from '@dokidoki/platform-i18n/enums'
import type { SupportedLocale } from '@dokidoki/contracts'
import type { RuntimeConfigFieldSpec } from '../types/site.ts'

export type RuntimeNamespaceCategory = 'domains' | 'integrations' | 'system'

type FiveLang = readonly [zhHans: string, zhHant: string, en: string, ja: string, ko: string]

export interface RuntimeNamespaceMeta {
  readonly category: RuntimeNamespaceCategory
  readonly icon: string
  readonly title: FiveLang
  readonly summary: FiveLang
}

const LOCALE_IDX: Readonly<Record<SupportedLocale, number>> = {
  'zh-Hans': 0,
  'zh-Hant': 1,
  en: 2,
  ja: 3,
  ko: 4,
}

function pickLocale(row: FiveLang, locale: string): string {
  const idx = LOCALE_IDX[locale as SupportedLocale] ?? 0
  return row[idx] ?? row[2]
}

export const RUNTIME_NAMESPACE_CATALOG: Readonly<Record<string, RuntimeNamespaceMeta>> = {
  accounts: {
    category: 'domains',
    icon: 'shield-alert',
    title: ['账号安全与权限防失能策略', '帳號安全與權限防失能策略', 'Account Safety & Anti-Lockout Policy', 'アカウント保護・自己ロック防止政策', '계정 안전 및 자기 잠금 방지 정책'],
    summary: ['防管理自我封禁/纪念化、最低活跃超管保底法定人数、系统角色保护与越权层级守卫', '防管理自我封鎖/紀念化、最低活躍超管保底法定人數、系統角色保護與越權層級守衛', 'Self-lockout prevention, minimum active super-admin quorum, system role protection, and privilege hierarchy guards', '自己凍結・追悼化防止、最低有効最高管理者数、システムロール保護、権限階層ガード', '자기 차단·추모화 방지, 최소 활성 최고 관리자 정족수, 시스템 역할 보호 및 권한 계층 가드'],
  },
  analytics: {
    category: 'domains',
    icon: 'trending-up',
    title: ['站点数据分析', '站點資料分析', 'Site Analytics', 'サイト分析', '사이트 데이터 분석'],
    summary: ['聚合统计周期、原始事件保留时长与审核 SLA 目标', '聚合統計週期、原始事件保留時長與審核 SLA 目標', 'Rollup intervals, raw event retention, and moderation SLA targets', '集計間隔、生イベント保持期間、審査 SLA 目標', '집계 주기, 원시 이벤트 보관 기간 및 검토 SLA 목표'],
  },
  'assets.gc': {
    category: 'domains',
    icon: 'trash',
    title: ['孤儿媒体资源回收', '孤兒媒體資源回收', 'Orphan Asset Garbage Collection', '孤立アセット回収 (GC)', '고아 미디어 자산 정리'],
    summary: ['未引用媒体对象宽限期、演练模式与单批清理上限', '未引用媒體物件寬限期、演練模式與單批清理上限', 'Unreferenced media grace period, dry-run toggle, and batch limits', '未参照メディアの猶予期間、ドライラン、バッチ上限', '미참조 미디어 유예 시간, 시뮬레이션 모드 및 배치 한도'],
  },
  auditquery: {
    category: 'domains',
    icon: 'shield-check',
    title: ['合规审计检索', '合規稽核檢索', 'Audit Log Query & Export', '監査ログ検索・出力', '감사 로그 조회 및 내보내기'],
    summary: ['高安审计分页大小、单次流式导出上限与检索时间窗', '高安稽核分頁大小、單次串流匯出上限與檢索時間窗', 'Audit query page limits, verified stream export cap, and time windows', '監査ログのページ上限、出力件数上限、検索期間', '감사 로그 페이지 한도, 스트림 내보내기 상한 및 조회 기간'],
  },
  circles: {
    category: 'domains',
    icon: 'users',
    title: ['社区兴趣圈子', '社群興趣圈子', 'Community Circles', 'コミュニティサークル', '커뮤니티 서클'],
    summary: ['建圈审批策略、单用户加圈上限、签到经验与热度重力', '建圈審批策略、單使用者加圈上限、簽到經驗與熱度重力', 'Circle creation policy, membership caps, check-in EXP, and hotness gravity', 'サークル作成承認、参加上限、チェックイン経験値', '서클 개설 승인 방식, 가입 한도, 출석 경험치 및 인기 가중치'],
  },
  cocreate: {
    category: 'domains',
    icon: 'message-square',
    title: ['共创投票与辩论', '共創投票與辯論', 'Co-Creation Polls & Debates', '共創投票・ディベート', '공동 창작 투표 및 토론'],
    summary: ['投票选项上限、辩论阵营切换冷却、问卷导出与二创深度', '投票選項上限、辯論陣營切換冷卻、問卷匯出與二創深度', 'Poll option caps, debate stance cooldown, form export TTL, and remix depth', '投票選択肢上限、陣営変更クールダウン、フォーム出力', '투표 선택지 한도, 토론 진영 전환 쿨타임 및 리믹스 깊이'],
  },
  danmaku: {
    category: 'domains',
    icon: 'film',
    title: ['弹幕与高级字幕', '彈幕與進階字幕', 'Danmaku & Scripted Overlays', '弾幕・高度スクリプト字幕', '탄막 및 고급 스크립트 자막'],
    summary: ['高赞弹幕阈值、高级脚本配额、保护字幕与分 P 弹幕池容量', '高讚彈幕閾值、進階腳本配額、保護字幕與分 P 彈幕池容量', 'High-upvote thresholds, advanced script quotas, and per-part pool caps', '高評価閾値、高度弾幕クォータ、パート別プール上限', '고추천 탄막 기준, 고급 스크립트 할당량 및 파트별 풀 한도'],
  },
  discovery: {
    category: 'domains',
    icon: 'sparkles',
    title: ['推荐与发现引擎', '推薦與探索引擎', 'Discovery & Recommendation', 'おすすめ・発見エンジン', '추천 및 탐색 엔진'],
    summary: ['协同过滤/标签/热度互动权重、作者打散窗口与冷启动扶持比例', '協同過濾/標籤/熱度互動權重、作者打散視窗與冷啟動扶持比例', 'CF/tag/hotness ranking weights, author scatter window, and cold-start boost', '協調フィルタ・タグ・熱量重み、投稿者分散、コールドスタート枠', '협업 필터링·태그·인기 가중치, 작성자 분산 및 콜드스타트 비율'],
  },
  federation: {
    category: 'domains',
    icon: 'globe',
    title: ['联邦宇宙与跨站互联', '聯邦宇宙與跨站互聯', 'Fediverse & Cross-Instance Federation', '連合宇宙・ActivityPub 連携', '연합우주 및 외부 인스턴스 연동'],
    summary: ['ActivityPub / ATProto 协议开关、实例域名白黑名单与 HTTP 签名校验', 'ActivityPub / ATProto 協定開關、實例網域白黑名單與 HTTP 簽章校驗', 'ActivityPub/ATProto toggles, domain allow/block lists, and HTTP signatures', 'ActivityPub/ATProto 設定、許可・遮断ドメイン、署名検証', 'ActivityPub/ATProto 활성화, 도메인 허용/차단 목록 및 서명 검증'],
  },
  feed: {
    category: 'domains',
    icon: 'layers',
    title: ['关注动态流扇出', '關注動態流扇出', 'Following Feed Fanout', 'フォローフィード配信', '팔로잉 피드 팬아웃'],
    summary: ['大 V 推拉结合粉丝阈值、扇出批次大小、未读上限与收件箱保留期', '大 V 推拉結合粉絲閾值、扇出批次大小、未讀上限與收件匣保留期', 'High-follower hybrid threshold, fanout batch size, and inbox retention', '有名投稿者閾値、ファンアウトバッチサイズ、受信箱保持日数', '인기 크리에이터 팔로워 기준, 팬아웃 배치 크기 및 보관 기간'],
  },
  growth: {
    category: 'domains',
    icon: 'award',
    title: ['用户等级与激励成长', '使用者等級與激勵成長', 'User Progression & Fanclubs', 'ユーザーレベル・成長報酬', '사용자 레벨 및 팬클럽 성장'],
    summary: ['等级经验阶梯、转正答题规则、签到里程碑硬币奖励与粉丝团亲密度', '等級經驗階梯、轉正答題規則、簽到里程碑硬幣獎勵與粉絲團親密度', 'Level EXP ladders, entrance quiz rules, check-in rewards, and fanclub intimacy', 'レベル経験値、昇格クイズ、チェックイン報酬、ファンクラブ親密度', '레벨 경험치, 정회원 퀴즈, 출석 보상 및 팬클럽 친밀도'],
  },
  'integrations.captcha': {
    category: 'integrations',
    icon: 'shield',
    title: ['人机验证码集成', '人機驗證碼整合', 'CAPTCHA Verification Provider', 'CAPTCHA 人間認証連携', 'CAPTCHA 봇 방지 연동'],
    summary: ['验证码驱动类型、前端站点公钥、服务端密钥与核验地址', '驗證碼驅動類型、前端站點公鑰、伺服端金鑰與核驗位址', 'CAPTCHA provider driver, site public key, secret key, and verification URL', 'CAPTCHA ドライバー、サイト公開鍵、シークレット、検証 URL', 'CAPTCHA 드라이버, 사이트 공개 키, 비밀 키 및 검증 URL'],
  },
  'integrations.embedding': {
    category: 'integrations',
    icon: 'bot',
    title: ['语义向量嵌入服务', '語義向量嵌入服務', 'Vector Embedding Provider', 'ベクトル埋め込み連携', '벡터 임베딩 모델 연동'],
    summary: ['文本/多模态向量化 API 地址、鉴权密钥、模型标识与向量维度', '文字/多模態向量化 API 位址、鑑權金鑰、模型標識與向量維度', 'Embedding inference endpoint, API key, model identifier, and vector dimensions', '埋め込み API エンドポイント、API キー、モデル名、次元数', '임베딩 API 엔드포인트, API 키, 모델명 및 벡터 차원 수'],
  },
  'integrations.geoip': {
    category: 'integrations',
    icon: 'globe',
    title: ['GeoIP 地域离线库', 'GeoIP 地域離線庫', 'GeoIP Location Database', 'GeoIP 地域データベース', 'GeoIP 위치 데이터베이스'],
    summary: ['本地 MaxMind MMDB IP 归属地数据库文件路径', '本機 MaxMind MMDB IP 歸屬地資料庫檔案路徑', 'Local filesystem path to MaxMind MMDB IP geolocation database', 'ローカル MaxMind MMDB データベースファイルパス', '로컬 MaxMind MMDB IP 위치 데이터베이스 파일 경로'],
  },
  'integrations.imageupload': {
    category: 'integrations',
    icon: 'image',
    title: ['图片上传网关', '圖片上傳閘道', 'External Image Upload Gateway', '画像アップロードゲートウェイ', '이미지 업로드 게이트웨이'],
    summary: ['外部图片存储网关 HTTP 端点与鉴权 Bearer 令牌', '外部圖片儲存閘道 HTTP 端點與鑑權 Bearer 權杖', 'Upstream image upload HTTP endpoint and authentication bearer token', '画像アップロード先エンドポイントと Bearer トークン', '외부 이미지 업로드 엔드포인트 및 Bearer 인증 토큰'],
  },
  'integrations.maildelivery': {
    category: 'integrations',
    icon: 'bell',
    title: ['邮件投递服务 (SMTP)', '郵件投遞服務 (SMTP)', 'SMTP Mail Delivery', 'メール配信 (SMTP)', '이메일 발송 (SMTP)'],
    summary: ['外发邮件 SMTP 服务器主机、端口、认证凭据与发信人地址', '外發郵件 SMTP 伺服器主機、連接埠、認證憑據與發信人位址', 'Outbound SMTP server host, port, credentials, and sender address', 'SMTP サーバーホスト、ポート、認証情報、送信元アドレス', 'SMTP 서버 호스트, 포트, 인증 계정 및 발신자 주소'],
  },
  'integrations.mediaproc': {
    category: 'integrations',
    icon: 'video',
    title: ['音视频转码引擎', '音視訊轉碼引擎', 'Media Transcoding Engine', 'メディア変換エンジン (FFmpeg)', '미디어 트랜스코딩 엔진'],
    summary: ['FFmpeg / FFprobe 二进制路径、解码最大像素保护与并发线程数', 'FFmpeg / FFprobe 二進位路徑、解碼最大像素保護與並行執行緒數', 'FFmpeg/FFprobe binary paths, max pixel guard, and worker thread count', 'FFmpeg/FFprobe パス、最大ピクセル上限、並列スレッド数', 'FFmpeg/FFprobe 실행 경로, 최대 픽셀 보호 및 작업 스레드 수'],
  },
  'integrations.realname': {
    category: 'integrations',
    icon: 'user-check',
    title: ['实名身份核验服务', '實名身分核驗服務', 'Real-Name Identity Verification', '本人確認サービス連携', '실명 본인인증 연동'],
    summary: ['创作者/高敏业务实名核验运行模式、外部网关地址与接口密钥', '創作者/高敏業務實名核驗運行模式、外部閘道位址與介面金鑰', 'Identity verification operating mode, upstream endpoint, and API key', '本人確認モード、外部エンドポイント、API キー', '실명 인증 운영 모드, 외부 게이트웨이 주소 및 API 키'],
  },
  'integrations.releasefeed': {
    category: 'integrations',
    icon: 'download',
    title: ['签名版本更新源', '簽章版本更新源', 'Signed Release Update Feed', '署名付きリリース配信源', '서명된 릴리스 업데이트 피드'],
    summary: ['默认版本索引地址、受信任签名公钥列表、私网 CIDR 与包体积上限', '預設版本索引位址、受信任簽章公鑰清單、私網 CIDR 與套件體積上限', 'Default release feed URL, trusted Ed25519 public keys, and bundle size cap', '既定フィード URL、信頼済み公開鍵、バンドルサイズ上限', '기본 업데이트 피드 URL, 신뢰 공개 키 목록 및 번들 크기 한도'],
  },
  'integrations.secretreader': {
    category: 'integrations',
    icon: 'key-round',
    title: ['外部密钥托管 (KMS)', '外部金鑰託管 (KMS)', 'External Secret Manager (KMS)', '外部シークレット管理 (KMS)', '외부 시크릿 매니저 (KMS)'],
    summary: ['云端密钥管家区域、访问密钥对及逻辑密钥资源绑定映射', '雲端金鑰管家區域、存取金鑰對及邏輯金鑰資源綁定映射', 'Cloud KMS region, access credentials, and logical secret resource bindings', 'クラウド KMS リージョン、アクセス資格情報、リソース紐付け', '클라우드 KMS 리전, 액세스 자격 증명 및 리소스 바인딩'],
  },
  'integrations.speechasr': {
    category: 'integrations',
    icon: 'file-text',
    title: ['语音识别自动字幕 (ASR)', '語音辨識自動字幕 (ASR)', 'Speech-to-Text Subtitle ASR', '音声認識自動字幕 (ASR)', '음성 인식 자동 자막 (ASR)'],
    summary: ['自动字幕驱动类型、远程 HTTP 推理端点或本地 Whisper CLI 模型路径', '自動字幕驅動類型、遠端 HTTP 推理端點或本機 Whisper CLI 模型路徑', 'ASR driver mode, remote HTTP inference endpoint, or local CLI model path', 'ASR ドライバー、HTTP 推論 URL、ローカル CLI モデルパス', 'ASR 드라이버, 원격 HTTP 추론 엔드포인트 및 로컬 CLI 모델 경로'],
  },
  'integrations.translate': {
    category: 'integrations',
    icon: 'globe',
    title: ['机器翻译服务集成', '機器翻譯服務整合', 'Machine Translation Provider', '機械翻訳プロバイダー連携', '기계 번역 서비스 연동'],
    summary: ['多语种翻译驱动引擎、接口地址、鉴权密钥、模型名称与超时秒数', '多語種翻譯驅動引擎、介面位址、鑑權金鑰、模型名稱與逾時秒數', 'Translation driver, upstream endpoint, API key, model name, and timeout', '翻訳ドライバー、エンドポイント、API キー、モデル、タイムアウト', '번역 드라이버, API 엔드포인트, 인증 키, 모델명 및 타임아웃'],
  },
  'integrations.videoupload': {
    category: 'integrations',
    icon: 'upload',
    title: ['视频分片上传网关', '影片分片上傳閘道', 'External Video Upload Gateway', '動画アップロードゲートウェイ', '동영상 업로드 게이트웨이'],
    summary: ['外部视频直传存储网关端点地址与服务端 Bearer 鉴权令牌', '外部影片直傳儲存閘道端點位址與伺服端 Bearer 鑑權權杖', 'Upstream video upload gateway endpoint and bearer authentication token', '動画アップロード先エンドポイントと Bearer トークン', '외부 동영상 업로드 엔드포인트 및 Bearer 인증 토큰'],
  },
  'integrations.webpush': {
    category: 'integrations',
    icon: 'bell',
    title: ['WebPush 与移动端推送', 'WebPush 與行動端推播', 'WebPush, APNs & FCM Delivery', 'WebPush・モバイルプッシュ通知', 'WebPush 및 모바일 푸시 알림'],
    summary: ['浏览器 WebPush VAPID 密钥对、iOS APNs 证书与 Android FCM 凭据', '瀏覽器 WebPush VAPID 金鑰對、iOS APNs 憑證與 Android FCM 憑據', 'Browser VAPID keypair, Apple APNs credentials, and Firebase FCM config', 'VAPID 鍵ペア、Apple APNs 証明書、Firebase FCM 設定', '브라우저 VAPID 키 쌍, Apple APNs 인증서 및 Firebase FCM 설정'],
  },
  library: {
    category: 'domains',
    icon: 'book-open',
    title: ['收藏夹与稍后再看', '收藏夾與稍後再看', 'Bookmarks & Watch Later Library', 'ブックマーク・後で見る', '북마크 및 나중에 볼 동영상'],
    summary: ['稍后再看容量上限、完播自动移出比例阈值、收藏上限与书签导出数', '稍後再看容量上限、完播自動移出比例閾值、收藏上限與書籤匯出數', 'Watch-later item cap, auto-remove completion threshold, and bookmark export limit', '後で見る上限、視聴完了自動削除率、ブックマーク出力上限', '나중에 보기 한도, 시청 완료 자동 제거 비율 및 내보내기 상한'],
  },
  moderation: {
    category: 'domains',
    icon: 'scale',
    title: ['内容审核与风纪众裁', '內容審核與風紀眾裁', 'Moderation, Credit & Community Jury', 'コンテンツ審査・信用スコア・陪審', '콘텐츠 검토, 신용 점수 및 배심원'],
    summary: ['案件领用租约、批量结案上限、信用分恢复规则、风纪众裁与社区附注门槛', '案件領用租約、批次結案上限、信用分恢復規則、風紀眾裁與社群附註門檻', 'Case lease TTL, batch resolve cap, credit score recovery, jury quorum, and community notes', '審査リース時間、一括処理上限、信用スコア回復、陪審定足数', '심사 임대 시간, 일괄 처리 상한, 신용 점수 회복 및 배심 정족수'],
  },
  monetization: {
    category: 'domains',
    icon: 'coins',
    title: ['创作变现与充电激励', '創作變現與充電激勵', 'Creator Monetization & Incentives', '収益化・スポンサー・創作奨励', '창작자 수익화 및 후원 인센티브'],
    summary: ['结算币种、平台分成基点、充电金额范围、激励金池与支付回调验签', '結算幣種、平台分成基點、充電金額範圍、激勵金池與支付回呼驗簽', 'Settlement currency, platform commission bps, sponsorship bounds, and incentive pool weights', '決済通貨、手数料率 (bps)、スポンサー金額範囲、奨励プール重み', '정산 통화, 플랫폼 수수료(bps), 후원 금액 범위 및 인센티브 가중치'],
  },
  notifications: {
    category: 'domains',
    icon: 'bell',
    title: ['消息通知聚合扇出', '訊息通知聚合扇出', 'Notification Folding & Delivery', '通知集約・非同期配信', '알림 묶음 및 비동기 발송'],
    summary: ['同类互动通知折叠时间窗、折叠头像数、扇出分块与异步缓冲队列容量', '同類互動通知摺疊時間窗、摺疊頭像數、扇出分塊與非同步緩衝佇列容量', 'Interaction folding window, recent actor preview count, fanout chunking, and buffer size', '通知集約ウィンドウ、表示アクター数、配信チャンク・バッファサイズ', '동일 알림 병합 시간창, 최근 행위자 수 및 비동기 버퍼 크기'],
  },
  oembed: {
    category: 'domains',
    icon: 'external-link',
    title: ['oEmbed 外部卡片嵌入', 'oEmbed 外部卡片嵌入', 'oEmbed Rich Card Provider', 'oEmbed 外部埋め込みカード', 'oEmbed 외부 리치 카드 임베드'],
    summary: ['站点对外 oEmbed 提供方名称、默认播放器宽高与允许嵌入的来源域名', '站點對外 oEmbed 提供方名稱、預設播放器寬高與允許嵌入的來源網域', 'Public oEmbed provider metadata, default embed dimensions, and allowed origins', 'oEmbed プロバイダー名、既定サイズ、許可オリジン一覧', 'oEmbed 제공자 이름, 기본 카드 크기 및 허용 오리진 목록'],
  },
  openplatform: {
    category: 'domains',
    icon: 'terminal',
    title: ['开放平台与 Webhook', '開放平台與 Webhook', 'Open Platform, Webhooks & RSS Feeds', 'オープンプラットフォーム・Webhook', '오픈 플랫폼, Webhook 및 피드'],
    summary: ['创作者/圈子 Webhook 数量上限、重试次数与超时毫秒、Bot 机器人与 RSS 源', '創作者/圈子 Webhook 數量上限、重試次數與逾時毫秒、Bot 機器人與 RSS 源', 'Webhook quotas, retry/timeout bounds, bot integration toggle, and syndication feeds', 'Webhook 上限・再試行・タイムアウト、Bot 機能、RSS フィード配信', 'Webhook 할당량, 재시도·타임아웃, 봇 활성화 및 RSS 피드 설정'],
  },
  operations: {
    category: 'domains',
    icon: 'sliders',
    title: ['站点运营位与客服工单', '站點營運位與客服工單', 'Site Placements, Tickets & Status', '運営枠・サポート・稼働監視', '사이트 운영 배너, 고객문의 및 상태'],
    summary: ['运营资源位缓存 TTL、并发弹窗上限、每日工单限额、健康采样与征稿活动上限', '營運資源位快取 TTL、並行彈窗上限、每日工單限額、健康取樣與徵稿活動上限', 'Placement cache TTL, active popup cap, daily support ticket limit, and health probes', '運営枠キャッシュ、ポップアップ上限、1日あたりチケット上限、稼働監視', '배너 캐시 TTL, 동시 팝업 한도, 일일 문의 제한 및 상태 샘플링'],
  },
  passkeys: {
    category: 'domains',
    icon: 'key',
    title: ['通行密钥认证 (Passkeys)', '通行金鑰認證 (Passkeys)', 'WebAuthn Passkey Authentication', 'パスキー認証 (WebAuthn)', '패스키 인증 (WebAuthn)'],
    summary: ['无密码登录开关、信赖方名称、单账号通行密钥上限、质询时效与生物核验策略', '無密碼登入開關、信賴方名稱、單帳號通行金鑰上限、質詢時效與生物核驗策略', 'Passkey sign-in toggle, RP display name, credential cap, challenge TTL, and UV policy', 'パスキー有効化、RP 表示名、登録上限、チャレンジ有効期間、本人確認要件', '패스키 로그인 활성화, RP 표시명, 등록 한도 및 사용자 검증 정책'],
  },
  pats: {
    category: 'domains',
    icon: 'key-round',
    title: ['个人访问令牌 (PAT)', '個人存取權杖 (PAT)', 'Personal Access Tokens (PAT)', '個人アクセストークン (PAT)', '개인 액세스 토큰 (PAT)'],
    summary: ['开发者 API 令牌开关、单账号最大令牌数、最长有效天数、允许权限域与临时封禁策略', '開發者 API 權杖開關、單帳號最大權杖數、最長有效天數、允許權限域與臨時封禁策略', 'PAT toggle, per-user token cap, max expiry days, allowed scopes, and suspension policy', 'PAT 有効化、ユーザー別上限、最大有効日数、許可スコープ、凍結時ポリシー', 'PAT 활성화, 계정당 토큰 상한, 최대 유효일, 허용 스코프 및 정지 정책'],
  },
  'platform.upload.policy': {
    category: 'system',
    icon: 'upload',
    title: ['全站上传大小、分片与请求体配额策略', '全站上傳大小、分片與請求體配額策略', 'Upload Size, Multipart & Body Quota Policy', 'アップロード容量・分割・リクエスト上限政策', '업로드 크기, 멀티파트 및 요청 본문 할당량 정책'],
    summary: ['35 类媒体用途按普通用户/创作者/VIP/管理员四档配额矩阵、批量分片签名数、流式空闲超时与后台传输限速', '35 類媒體用途依一般會員/創作者/VIP/管理員四檔配額矩陣、批次分片簽章數、串流閒置逾時與背景傳輸限速', '35-purpose by 4-tier upload size/MIME matrix, batch multipart presign caps, stream idle timeout, and QoS bandwidth limits', '35用途×4会員ランク別容量・MIME上限、一括署名パート数、ストリーム無通信タイムアウト、背景帯域制限', '35종 미디어 용도×4단계 등급별 크기·MIME 매트릭스, 일괄 서명 파트 수, 유휴 타임아웃 및 배경 대역폭 제한'],
  },
  'platform.webpolicy': {
    category: 'system',
    icon: 'shield',
    title: ['Web 跨域与准入安全策略', 'Web 跨域與准入安全策略', 'Platform CORS, Headers & Admission Policy', 'Web CORS・セキュリティヘッダー政策', '플랫폼 CORS, 보안 헤더 및 가입 정책'],
    summary: ['平台层 CORS 允许跨域源、HSTS / Frame / Referrer 安全头与注册默认准入模式', '平台層 CORS 允許跨域源、HSTS / Frame / Referrer 安全標頭與註冊預設准入模式', 'CORS allowed origins, HTTP security headers (HSTS/Frame/Referrer), and default admission mode', 'CORS 許可オリジン、HSTS 等のセキュリティヘッダー、既定入会モード', 'CORS 허용 오리진, HTTP 보안 헤더 및 기본 가입 허용 모드'],
  },
  playgrounds: {
    category: 'domains',
    icon: 'sparkles',
    title: ['节庆活动与互动游乐场', '節慶活動與互動遊樂場', 'Festivals, Raffles & Time Capsules', '季節イベント・抽選・タイムカプセル', '시즌 축제, 추첨 및 타임캡슐'],
    summary: ['节庆特效紧急熔断开关、抽奖最低账号资历与等级、口令空投长度及时光胶囊跨度', '節慶特效緊急熔斷開關、抽獎最低帳號資歷與等級、口令空投長度及時光膠囊跨度', 'Festival kill-switch, raffle account age/level requirements, airdrops, and time capsules', 'イベント緊急停止、抽選参加条件、合言葉エアドロップ、タイムカプセル上限', '시즌 이벤트 긴급 중지, 추첨 참가 자격, 에어드롭 및 타임캡슐 한도'],
  },
  promotions: {
    category: 'domains',
    icon: 'shopping-bag',
    title: ['花火商单与信息流推广', '花火商單與資訊流推廣', 'Brand Deals Escrow & Native Promotions', '企業案件エスクロー・ネイティブ広告', '브랜드 협찬 에스크로 및 네이티브 광고'],
    summary: ['商单平台抽成与自动验收天数、信息流广告穿插密度、频次控制及青少年/VIP 免广告', '商單平台抽成與自動驗收天數、資訊流廣告穿插密度、頻次控制及青少年/VIP 免廣告', 'Brand-deal commission & auto-accept window, feed ad cadence, daily caps, and VIP/youth ad suppression', '企業案件手数料・自動検収日数、広告挿入間隔、日次上限、VIP/青少年非表示', '브랜드 협찬 수수료·자동 승인일, 피드 광고 노출 빈도 및 청소년/VIP 광고 제외'],
  },
  qa: {
    category: 'domains',
    icon: 'message-square',
    title: ['问答与硬币悬赏社区', '問答與硬幣懸賞社群', 'Q&A Community & Coin Bounties', 'Q&A 質問箱・コイン懸賞', 'Q&A 커뮤니티 및 코인 현상금'],
    summary: ['问答与悬赏开关、硬币悬赏上下限、有效时长、无人采纳退回策略与低质回答折叠比', '問答與懸賞開關、硬幣懸賞上下限、有效時長、無人採納退回策略與低質回答摺疊比', 'Q&A and coin bounty toggles, bounty amount/TTL bounds, timeout policy, and downvote folding', 'Q&A・懸賞有効化、懸賞コイン範囲・期間、期限切れ処理、低評価折りたたみ基準', 'Q&A 및 현상금 활성화, 코인 범위·유효시간, 만료 정책 및 비추천 접기 기준'],
  },
  relationships: {
    category: 'domains',
    icon: 'heart',
    title: ['社交关注与关系链', '社交關注與關係鏈', 'Social Graph & Following Quotas', 'フォロー関係・ソーシャルグラフ', '소셜 팔로우 및 관계 그래프'],
    summary: ['普通关注、特别关注与悄悄关注人数上限，以及共同关注好友推荐缓存与条数', '普通關注、特別關注與悄悄關注人數上限，以及共同關注好友推薦快取與筆數', 'Following, special-following, and whisper-following limits plus mutual-friend recommendation cache', 'フォロー・特別フォロー・こっそりフォロー上限、共通友人おすすめキャッシュ', '일반·특별·비공개 팔로우 한도 및 함께 아는 친구 추천 캐시'],
  },
  riskcontrol: {
    category: 'domains',
    icon: 'shield-alert',
    title: ['实时风控与反作弊引擎', '即時風控與反作弊引擎', 'Real-Time Risk Control & Anti-Fraud', 'リアルタイムリスク制御・不正対策', '실시간 리스크 제어 및 부정행위 방지'],
    summary: ['注册/登录失败/评论突发限流窗口、风控评分阈值、质询票据 TTL 与异常刷量自动回滚', '註冊/登入失敗/評論突發限流視窗、風控評分閾值、質詢票據 TTL 與異常刷量自動回滾', 'Registration/login/comment velocity caps, risk score threshold, challenge TTL, and spike auto-rollback', '登録・ログイン・コメント頻度制限、リスク閾値、不正再生スパイク自動ロールバック', '가입·로그인·댓글 속도 제한, 위험 점수 임계치 및 어뷰징 자동 롤백'],
  },
  search: {
    category: 'domains',
    icon: 'search',
    title: ['全文与语义混合检索', '全文與語義混合檢索', 'Hybrid Full-Text, Vector & Visual Search', 'ハイブリッド全文・意味・画像検索', '하이브리드 전문·시맨틱·이미지 검색'],
    summary: ['搜索引擎故障本地降级、入库自动向量化、语义混合权重、热搜半衰期与拼写纠错距离', '搜尋引擎故障本機降級、入庫自動向量化、語義混合權重、熱搜半衰期與拼寫糾錯距離', 'Local fallback toggle, auto-embedding on index, semantic alpha, hot-search decay, and typo distance', 'ローカル縮退、自動ベクトル化、意味検索重み、急上昇半減期、編集距離上限', '로컬 폴백, 색인 시 자동 임베딩, 시맨틱 가중치, 인기 검색어 반감기 및 오타 보정'],
  },
  'security.headers': {
    category: 'system',
    icon: 'lock',
    title: ['全局 HTTP 安全响应头', '全域 HTTP 安全回應標頭', 'Global HTTP Security Headers', 'グローバル HTTP セキュリティヘッダー', '전역 HTTP 보안 응답 헤더'],
    summary: ['全局 HSTS 强制 HTTPS、X-Frame-Options 防点击劫持、Referrer 与浏览器权限策略头', '全域 HSTS 強制 HTTPS、X-Frame-Options 防點擊劫持、Referrer 與瀏覽器權限策略標頭', 'Global HSTS, X-Frame-Options clickjacking guard, Referrer-Policy, and Permissions-Policy', 'HSTS、X-Frame-Options、Referrer-Policy、Permissions-Policy 設定', '전역 HSTS, X-Frame-Options 클릭재킹 방지, Referrer 및 권한 정책 헤더'],
  },
  storefront: {
    category: 'domains',
    icon: 'wallet',
    title: ['大会员权益与会员购商城', '大會員權益與會員購商城', 'VIP Subscriptions & Creator Storefront', 'VIP 会員特典・クリエイターストア', 'VIP 멤버십 및 크리에이터 스토어'],
    summary: ['大会员续费宽限期、月度硬币/优惠券发放、高码率 HDR 门槛、付费内容抽成与库存锁定', '大會員續費寬限期、月度硬幣/優惠券發放、高碼率 HDR 門檻、付費內容抽成與庫存鎖定', 'VIP grace period, monthly coin/coupon perks, high-bitrate HDR gate, paid-content bps, and merch holds', 'VIP 猶予期間、月次コイン・クーポン特典、高画質 HDR 条件、有料販売手数料', 'VIP 유예 기간, 월간 코인·쿠폰 혜택, 고화질 HDR 기준 및 유료 콘텐츠 수수료'],
  },
  studio: {
    category: 'domains',
    icon: 'video',
    title: ['创作中心工作台', '創作中心工作台', 'Creator Studio Workbench', 'クリエイタースタジオ作業台', '크리에이터 스튜디오 워크벤치'],
    summary: ['稿件草稿历史版本上限、批量操作条数、创作者屏蔽词容量、封面实验样本与数据导出时效', '稿件草稿歷史版本上限、批次操作筆數、創作者屏蔽詞容量、封面實驗樣本與資料匯出時效', 'Draft version cap, batch action size, creator blocked-word limit, A/B sample size, and export TTL', '下書き世代上限、一括操作件数、NG ワード上限、A/B テスト標本数、出力有効期限', '초안 버전 상한, 일괄 작업 수, 차단어 한도, A/B 실험 표본 크기 및 내보내기 TTL'],
  },
  'system.async.policy': {
    category: 'system',
    icon: 'activity',
    title: ['异步队列、事务发件箱退避与冷归档生命周期', '非同步佇列、交易發件匣退避與冷封存生命週期', 'Async Queues, Outbox Backoff & Cold Archive ILM', '非同期キュー・Outbox 退避・コールドアーカイブ政策', '비동기 큐, 아웃박스 백오프 및 콜드 아카이브 수명 주기'],
    summary: ['事务发件箱空闲指数退避轮询、已完成任务保留期、审计日志 zstd 冷存归档与冷热对象自动分层水位', '交易發件匣閒置指數退避輪詢、已完成任務保留期、稽核日誌 zstd 冷存封存與冷熱物件自動分層水位', 'Adaptive outbox idle poll backoff, finished job retention, zstd audit cold archiving, and blob auto-tiering watermarks', 'Outbox アイドル指数バックオフ、完了ジョブ保持日数、監査ログ zstd アーカイブ、Blob 自動階層化閾値', '아웃박스 유휴 지수 백오프, 완료 작업 보관일, 감사 로그 zstd 아카이브 및 객체 자동 계층화 수위'],
  },
  'system.backup.policy': {
    category: 'system',
    icon: 'archive',
    title: ['全景一致性备份与自动校验策略', '全景一致性備份與自動校驗策略', 'Panoramic Backup & Verification Policy', 'パノラマ一貫性バックアップ・自動検証政策', '파노라마 일관성 백업 및 자동 검증 정책'],
    summary: ['定时全景快照 Cron 计划、增量对象存储打包、备份后自动试恢复校验、保留份数与系统升级前自动备份钩子', '定時全景快照 Cron 排程、增量物件儲存打包、備份後自動試還原校驗、保留份數與系統升級前自動備份鉤子', 'Scheduled panoramic snapshot cron, incremental CAS blobs, post-backup dry-run verification, retention count, and pre-update safety hook', '定期スナップショット Cron、増分 Blob 保存、バックアップ後自動復元検証、保持世代数、更新前自動保護フック', '정기 스냅샷 Cron, 증분 Blob 백업, 백업 후 복원 검증, 보관 개수 및 시스템 업데이트 전 자동 백업 훅'],
  },
  'system.cache.policy': {
    category: 'system',
    icon: 'zap',
    title: ['多级缓存内存预算与远端熔断旁路策略', '多級快取記憶體預算與遠端熔斷旁路策略', 'Multi-Tier Cache Memory Budget & L2 Circuit Policy', '多層キャッシュメモリ予算・L2 遮断バイパス政策', '다계층 캐시 메모리 예산 및 L2 서킷 바이패스 정책'],
    summary: ['进程内 W-TinyLFU 总内存上限、按业务命名空间容量与 TTL 覆写、异步 L2 回填队列及远端故障自动旁路熔断', '行程內 W-TinyLFU 總記憶體上限、依業務命名空間容量與 TTL 覆寫、非同步 L2 回填佇列及遠端故障自動旁路熔斷', 'Global W-TinyLFU memory ceiling, per-namespace entry/TTL budgets, async L2 backfill queue, and consecutive-failure L2 bypass', '全体 W-TinyLFU メモリ上限、名前空間別件数・TTL 予算、非同期 L2 書き戻しキュー、連続障害時の自動バイパス', '전역 W-TinyLFU 메모리 상한, 네임스페이스별 항목·TTL 예산, 비동기 L2 백필 큐 및 연속 장애 시 자동 우회'],
  },
  'system.migrations': {
    category: 'system',
    icon: 'arrow-right-left',
    title: ['集群跨引擎迁移分布式租约状态', '叢集跨引擎遷移分散式租約狀態', 'Cluster Live Migration Distributed Fencing Leases', 'クラスタ異種エンジン移行分散フェンシングリース', '클러스터 라이브 마이그레이션 분산 펜싱 임대'],
    summary: ['无状态高可用集群在线数据迁移互斥租约与断点续传水位受管快照', '無狀態高可用叢集線上資料遷移互斥租約與斷點續傳水位受管快照', 'Managed distributed CAS fencing leases coordinating single-leader online migrations in stateless_ha clusters', 'stateless_ha クラスタでのオンライン移行を単一リーダーに制御する分散 CAS フェンシング状態', 'stateless_ha 클러스터에서 단일 리더 온라인 마이그레이션을 조율하는 분산 CAS 펜싱 임대 상태'],
  },
  'system.topology': {
    category: 'system',
    icon: 'database',
    title: ['动态存储拓扑受管快照', '動態儲存拓撲受管快照', 'Managed Storage Topology Snapshot', '動的ストレージトポロジスナップショット', '동적 스토리지 토폴로지 스냅샷'],
    summary: ['由「动态存储拓扑与跨引擎迁移」专属受管的存储节点、角色绑定与集群模式镜像', '由「動態儲存拓撲與跨引擎遷移」專屬受管的儲存節點、角色綁定與叢集模式鏡像', 'Read-only mirror of physical stores, role bindings, and cluster mode managed via Storage Topology', 'ストレージトポロジ画面で専用管理される物理ノード・ロール割当ミラー', '스토리지 토폴로지 전용 인터페이스로 관리되는 물리 노드 및 역할 바인딩 미러'],
  },
  systemupdate: {
    category: 'domains',
    icon: 'refresh-cw',
    title: ['多目标自更新编排策略', '多目標自更新編排策略', 'System Self-Update Orchestration Policy', 'マルチターゲット自動更新ポリシー', '다중 대상 자체 업데이트 오케스트레이션 정책'],
    summary: ['自动检查周期、Cron 维护窗口、灰度放量遵从、脚本与远端租约超时及生命周期通知 Webhook', '自動檢查週期、Cron 維護視窗、灰度放量遵從、腳本與遠端租約逾時及生命週期通知 Webhook', 'Automation mode, cron maintenance windows, rollout compliance, script/lease timeouts, and lifecycle webhooks', '自動更新モード、Cron 保守ウィンドウ、ロールアウト制御、スクリプト・リース期限、通知 Webhook', '자동화 모드, Cron 점검 창, 롤아웃 정책, 스크립트·임대 타임아웃 및 알림 Webhook'],
  },
  tags: {
    category: 'domains',
    icon: 'tag',
    title: ['全站标签与层级分类', '全站標籤與層級分類', 'Tag Taxonomy & Curation', 'タグ階層・キュレーション管理', '태그 계층 및 큐레이션 관리'],
    summary: ['普通用户建签开关、高频标签自动锁定阈值、父子层级深度、单签父级数与精选作品上限', '一般使用者建籤開關、高頻標籤自動鎖定閾值、父子層級深度、單籤父級數與精選作品上限', 'User tag creation toggle, auto-lock usage threshold, hierarchy depth, and featured works cap', 'ユーザーのタグ作成可否、自動ロック利用数閾値、階層深さ、注目作品上限', '사용자 태그 생성 허용, 자동 잠금 사용량 임계치, 계층 깊이 및 추천 작품 상한'],
  },
  topics: {
    category: 'domains',
    icon: 'flag',
    title: ['热点话题与专题时间线', '熱點話題與專題時間線', 'Trending Topics & Event Timelines', 'トレンドトピック・タイムライン', '트렌드 토픽 및 이벤트 타임라인'],
    summary: ['话题热度衰减重力、单作品关联话题上限、话题主持人与置顶作品配额及热榜缓存秒数', '話題熱度衰減重力、單作品關聯話題上限、話題主持人與置頂作品配額及熱榜快取秒數', 'Topic hotness gravity, topics per work, topic host/pin caps,timeline events, and trending cache TTL', 'トピック熱量減衰、作品あたりトピック数、ホスト・固定上限、トレンドキャッシュ', '토픽 인기 감쇠 계수, 작품당 토픽 수, 호스트·고정 한도 및 트렌드 캐시 TTL'],
  },
  translation: {
    category: 'domains',
    icon: 'globe',
    title: ['社区多语种翻译配额', '社群多語種翻譯配額', 'Community Content Translation Quotas', 'コミュニティ多言語翻訳クォータ', '커뮤니티 다국어 번역 할당량'],
    summary: ['前端内容一键翻译开关、单段文本最大字数、结果缓存时间、登录用户与访客每日配额', '前端內容一鍵翻譯開關、單段文字最大字數、結果快取時間、登入使用者與訪客每日配額', 'Content translation toggle, max text length, cache TTL, daily user/guest quotas, and target locales', '翻訳機能スイッチ、最大文字数、キャッシュ時間、会員・ゲスト日次上限、対応言語', '콘텐츠 번역 활성화, 최대 글자 수, 캐시 TTL, 회원·게스트 일일 할당량 및 지원 언어'],
  },
  vanity: {
    category: 'domains',
    icon: 'link',
    title: ['个性短链与装扮兑换券', '個性短鏈與裝扮兌換券', 'Vanity Handles & Cosmetic Vouchers', 'カスタムハンドル・装飾バウチャー', '커스텀 핸들 및 꾸미기 바우처'],
    summary: ['用户个性短链最短/最长字符、连字符与下划线规则、改名冷却期、系统保留词与兑换券有效期', '使用者個性短鏈最短/最長字元、連字號與底線規則、改名冷卻期、系統保留詞與兌換券效期', 'Handle length bounds, hyphen/underscore rules, rename cooldown days, reserved handles, and voucher expiry', 'カスタム ID 文字数・記号ルール、変更クールダウン日数、予約語、バウチャー有効日数', '핸들 길이 범위, 하이픈·밑줄 허용 규칙, 변경 쿨타임, 예약어 및 바우처 만료일'],
  },
  visualworks: {
    category: 'domains',
    icon: 'image',
    title: ['插画漫画与摄影作品', '插畫漫畫與攝影作品', 'Illustrations, Manga & Photography', 'イラスト・マンガ・写真作品', '일러스트, 만화 및 사진 작품'],
    summary: ['画集与漫画单话最大页数、原图字节上限、默认剥离 GPS/EXIF 隐私信息、提取主色数与 AIGC 策略', '畫集與漫畫單話最大頁數、原圖位元組上限、預設剝離 GPS/EXIF 隱私資訊、擷取主色數與 AIGC 策略', 'Portfolio/manga page caps, max original file bytes, default GPS/EXIF scrubbing, palette colors, and AIGC filter', '作品集・マンガページ上限、原画サイズ上限、GPS/EXIF 自動除去、AIGC 既定フィルタ', '포트폴리오·만화 페이지 상한, 원본 파일 크기, GPS/EXIF 자동 제거 및 AIGC 필터'],
  },
  wiki: {
    category: 'domains',
    icon: 'book-open',
    title: ['社区共编百科词条', '社群共編百科詞條', 'Collaborative Community Wiki', 'コミュニティ共同編集百科 (Wiki)', '커뮤니티 공동 편집 위키'],
    summary: ['百科共编开关、单用户待审修订提案上限、词条别名与标签上限、术语高亮批大小及正文字数上限', '百科共編開關、單使用者待審修訂提案上限、詞條別名與標籤上限、術語高亮批大小及正文字數上限', 'Wiki toggle, pending revision cap per user, alias/tag limits, glossary cache TTL, and body rune limit', '百科有効化、未審査提案上限、別名・タグ数上限、用語集キャッシュ、本文最大文字数', '위키 활성화, 사용자당 대기 제안 상한, 별칭·태그 한도, 용어집 캐시 및 본문 글자 수'],
  },
}

const OWNER_LABELS: Readonly<Record<string, FiveLang>> = {
  'domains.accounts': ['账号身份域', '帳號身分域', 'Accounts Domain', 'アカウントドメイン', '계정 신원 도메인'],
  'domains.analytics': ['数据分析域', '資料分析域', 'Analytics Domain', '分析ドメイン', '데이터 분석 도메인'],
  'domains.assets': ['媒体资产域', '媒體資產域', 'Media Assets Domain', 'メディア資産ドメイン', '미디어 자산 도메인'],
  'domains.auditquery': ['合规审计域', '合規稽核域', 'Audit Query Domain', '監査検索ドメイン', '감사 조회 도메인'],
  'domains.bookmarks': ['书签与收藏域', '書籤與收藏域', 'Library & Bookmarks Domain', 'ライブラリドメイン', '라이브러리 도메인'],
  'domains.circles': ['兴趣圈子域', '興趣圈子域', 'Circles Domain', 'サークルドメイン', '서클 도메인'],
  'domains.cocreate': ['共创互动域', '共創互動域', 'Co-Creation Domain', '共創ドメイン', '공동 창작 도메인'],
  'domains.danmaku': ['弹幕与字幕域', '彈幕與字幕域', 'Danmaku Domain', '弾幕ドメイン', '탄막 도메인'],
  'domains.discovery': ['推荐发现域', '推薦探索域', 'Discovery Domain', '発見ドメイン', '탐색 추천 도메인'],
  'domains.federation': ['联邦互联域', '聯邦互聯域', 'Federation Domain', '連合ドメイン', '연합 도메인'],
  'domains.feed': ['关注动态域', '關注動態域', 'Feed Domain', 'フィードドメイン', '피드 도메인'],
  'domains.growth': ['等级成长域', '等級成長域', 'Growth Domain', '成長ドメイン', '성장 도메인'],
  'domains.moderation': ['内容审核域', '內容審核域', 'Moderation Domain', '審査ドメイン', '콘텐츠 검토 도메인'],
  'domains.monetization': ['创作变现域', '創作變現域', 'Monetization Domain', '収益化ドメイン', '수익화 도메인'],
  'domains.notifications': ['消息通知域', '訊息通知域', 'Notifications Domain', '通知ドメイン', '알림 도메인'],
  'domains.oembed': ['外部嵌入域', '外部嵌入域', 'oEmbed Domain', 'oEmbed ドメイン', 'oEmbed 도메인'],
  'domains.openplatform': ['开放平台域', '開放平台域', 'Open Platform Domain', '開放基盤ドメイン', '오픈 플랫폼 도메인'],
  'domains.operations': ['站点运营域', '站點營運域', 'Operations Domain', '運営ドメイン', '운영 도메인'],
  'domains.passkeys': ['通行密钥域', '通行金鑰域', 'Passkeys Domain', 'パスキードメイン', '패스키 도메인'],
  'domains.pats': ['访问令牌域', '存取權杖域', 'Access Tokens Domain', 'PAT ドメイン', '액세스 토큰 도메인'],
  'domains.playgrounds': ['互动游乐场域', '互動遊樂場域', 'Playgrounds Domain', 'イベントドメイン', '플레이그라운드 도메인'],
  'domains.promotions': ['商业推广域', '商業推廣域', 'Promotions Domain', 'プロモーションドメイン', '프로모션 도메인'],
  'domains.qa': ['问答悬赏域', '問答懸賞域', 'Q&A Domain', 'Q&A ドメイン', 'Q&A 도메인'],
  'domains.relationships': ['社交关系域', '社交關係域', 'Relationships Domain', '関係ドメイン', '소셜 관계 도메인'],
  'domains.riskcontrol': ['安全风控域', '安全風控域', 'Risk Control Domain', 'リスク制御ドメイン', '리스크 제어 도메인'],
  'domains.runtimeconfig': ['运行时控制域', '執行時控制域', 'Runtime Control Domain', '実行時制御ドメイン', '런타임 제어 도메인'],
  'domains.search': ['混合检索域', '混合檢索域', 'Search Domain', '検索ドメイン', '검색 도메인'],
  'domains.storefront': ['会员商城域', '會員商城域', 'Storefront Domain', 'ストアドメイン', '스토어 도메인'],
  'domains.studio': ['创作中心域', '創作中心域', 'Creator Studio Domain', 'スタジオドメイン', '크리에이터 스튜디오 도메인'],
  'domains.systemupdate': ['系统自更新域', '系統自更新域', 'System Update Domain', 'システム更新ドメイン', '시스템 업데이트 도메인'],
  'domains.tags': ['标签治理域', '標籤治理域', 'Tags Domain', 'タグドメイン', '태그 도메인'],
  'domains.topics': ['话题专题域', '話題專題域', 'Topics Domain', 'トピックドメイン', '토픽 도메인'],
  'domains.translation': ['多语翻译域', '多語翻譯域', 'Translation Domain', '翻訳ドメイン', '번역 도메인'],
  'domains.vanity': ['个性短链域', '個性短鏈域', 'Vanity Domain', 'カスタム ID ドメイン', '커스텀 핸들 도메인'],
  'domains.visualworks': ['视觉作品域', '視覺作品域', 'Visual Works Domain', '視覚作品ドメイン', '비주얼 작품 도메인'],
  'domains.wiki': ['社区百科域', '社群百科域', 'Wiki Domain', '百科ドメイン', '위키 도메인'],
  'system.controlconfig': ['系统配置内核', '系統設定核心', 'System Control Plane', 'システム制御基盤', '시스템 제어 코어'],
  'system.eventbus': ['事件总线与发件箱内核', '事件匯流排與發件匣核心', 'System Event Bus & Outbox', 'イベントバス・Outbox 基盤', '이벤트 버스 및 아웃박스 커널'],
  'system.hotcache': ['热点多级缓存内核', '熱點多級快取核心', 'System Hot Cache Kernel', 'ホットキャッシュ基盤', '핫 캐시 커널'],
  'system.storage': ['系统存储内核', '系統儲存核心', 'System Storage Kernel', 'ストレージ基盤', '스토리지 커널'],
  'platform.webpolicy': ['Web 安全网关', 'Web 安全閘道', 'Platform Web Policy', 'Web ポリシー基盤', '플랫폼 웹 정책'],
}

const GROUP_LABELS: Readonly<Record<string, FiveLang>> = {
  general: ['基础参数设置', '基礎參數設定', 'General Settings', '基本設定', '기본 설정'],
  self_protection: ['自我失能防护', '自我失能防護', 'Self-Lockout Protection', '自己ロックアウト防止', '자기 잠금 방지'],
  quorum_hierarchy: ['超管法定保底与权限层级', '超管法定保底與權限層級', 'Super-Admin Quorum & Hierarchy', '最高管理者定足数と権限階層', '최고 관리자 정족수 및 권한 계층'],
  lifecycle: ['账号生命周期门禁', '帳號生命週期門禁', 'Account Lifecycle Gates', 'ライフサイクル制御', '계정 수명주기 게이트'],
  brand_deals: ['花火商单撮合与托管', '花火商單撮合與託管', 'Brand Deal Escrow', '企業案件エスクロー', '브랜드 협찬 에스크로'],
  native_ads: ['信息流原生推广策略', '資訊流原生推廣策略', 'Native Feed Promotions', 'ネイティブ広告配信', '네이티브 피드 광고'],
  security: ['安全防护与签名校验', '安全防護與簽章校驗', 'Security & Verification', 'セキュリティ・署名検証', '보안 및 서명 검증'],
  discovery: ['推荐曝光与分发过滤', '推薦曝光與分發過濾', 'Discovery & Filtering', 'おすすめ・露出制御', '탐색 및 노출 필터'],
  download: ['原文件下载保护', '原檔案下載保護', 'Download Protection', 'ダウンロード保護', '다운로드 보호'],
  limits: ['容量与配额上限', '容量與配額上限', 'Limits', '容量・クォータ上限', '용량 및 할당량 한도'],
  media: ['图像元数据与色彩处理', '圖像詮釋資料與色彩處理', 'Media Metadata & Color', '画像メタデータ・色彩処理', '미디어 메타데이터 처리'],
  moderation: ['敏感内容审核门禁', '敏感內容審核門禁', 'Moderation Gates', 'センシティブ審査制御', '민감 콘텐츠 검토 게이트'],
  curation: ['精选推荐编排', '精選推薦編排', 'Featured Curation', '注目作品キュレーション', '추천 작품 큐레이션'],
  governance: ['标签创建与自动锁定', '標籤建立與自動鎖定', 'Creation & Auto-Lock Governance', '作成・自動ロック管理', '생성 및 자동 잠금 거버넌스'],
  hierarchy: ['父子分类层级约束', '父子分類層級約束', 'Taxonomy Hierarchy Bounds', '親子階層ルール', '계층 구조 제약'],
  subscriptions: ['用户订阅配额', '使用者訂閱配額', 'User Subscription Quotas', '購読数上限', '사용자 구독 한도'],
  apns: ['Apple APNs 推送凭据', 'Apple APNs 推播憑據', 'Apple Push Notification (APNs)', 'Apple APNs 設定', 'Apple APNs 푸시 인증'],
  fcm: ['Firebase FCM 推送凭据', 'Firebase FCM 推播憑據', 'Firebase Cloud Messaging (FCM)', 'Firebase FCM 設定', 'Firebase FCM 푸시 인증'],
  vapid: ['浏览器 WebPush VAPID 密钥', '瀏覽器 WebPush VAPID 金鑰', 'Browser WebPush (VAPID)', 'ブラウザ WebPush (VAPID)', '브라우저 WebPush (VAPID)'],
  admission: ['用户准入控制', '使用者准入控制', 'User Admission Policy', 'ユーザー入会制御', '사용자 가입 정책'],
  cors: ['跨域资源共享 (CORS)', '跨域資源共享 (CORS)', 'Cross-Origin Resource Sharing (CORS)', 'CORS オリジン設定', '교차 출처 리소스 공유 (CORS)'],
  smtp: ['SMTP 邮件服务器连接', 'SMTP 郵件伺服器連線', 'SMTP Server Connection', 'SMTP サーバー接続', 'SMTP 메일 서버 연결'],
  asr: ['语音识别推理配置', '語音辨識推理設定', 'Speech Recognition Inference', '音声認識推論設定', '음성 인식 추론 설정'],
  infrastructure: ['底层存储与集群拓扑', '底層儲存與叢集拓撲', 'Storage & Cluster Topology', 'ストレージ・クラスタ構成', '스토리지 및 클러스터 토폴로지'],
  captcha: ['人机验证接入参数', '人機驗證接入參數', 'CAPTCHA Provider Credentials', 'CAPTCHA 接続設定', 'CAPTCHA 연동 설정'],
  embedding: ['向量嵌入模型参数', '向量嵌入模型參數', 'Embedding Model Endpoint', 'ベクトル埋め込み設定', '임베딩 모델 설정'],
  geoip: ['离线地域库路径', '離線地域庫路徑', 'GeoIP Database Path', 'GeoIP ファイルパス', 'GeoIP 데이터베이스 경로'],
  imageupload: ['图片上传网关凭证', '圖片上傳閘道憑證', 'Image Upload Endpoint', '画像アップロード接続', '이미지 업로드 연결'],
  mediaproc: ['音视频编解码参数', '音視訊編解碼參數', 'FFmpeg Transcoder Settings', 'FFmpeg 変換パラメータ', 'FFmpeg 트랜스코더 설정'],
  realname: ['实名认证网关参数', '實名認證閘道參數', 'Real-Name Gateway Settings', '本人確認ゲートウェイ', '실명 인증 게이트웨이'],
  releasefeed: ['系统发布源信任锚点', '系統發佈源信任錨點', 'Release Feed & Trust Anchors', 'リリース配信源と信頼鍵', '릴리스 피드 및 신뢰 키'],
  secretreader: ['云端密钥访问凭证', '雲端金鑰存取憑證', 'Cloud Secret Reader Credentials', '外部シークレット接続', '외부 시크릿 리더 자격 증명'],
  translate: ['机器翻译网关参数', '機器翻譯閘道參數', 'Translation Engine Endpoint', '機械翻訳エンジン接続', '기계 번역 엔진 연결'],
  videoupload: ['视频上传网关凭证', '影片上傳閘道憑證', 'Video Upload Endpoint', '動画アップロード接続', '동영상 업로드 연결'],
  automation: ['自动化巡检与维护窗口', '自動化巡檢與維護視窗', 'Automation & Maintenance Windows', '自動巡回と保守ウィンドウ', '자동 점검 및 유지보수 창'],
  policy: ['灰度放量与回滚策略', '灰度放量與回滾策略', 'Rollout & Rollback Policy', 'ロールアウトとロールバック政策', '롤아웃 및 롤백 정책'],
  targets: ['目标世代与脚本默认参数', '目標世代與腳本預設參數', 'Target Generations & Script Defaults', 'ターゲット世代とスクリプト既定値', '대상 세대 및 스크립트 기본값'],
  remote: ['远端 Webhook 与收敛租约', '遠端 Webhook 與收斂租約', 'Remote Webhooks & Convergence Leases', 'リモート Webhook と収束リース', '원격 Webhook 및 수렴 임대'],
  notification: ['外部运维生命周期通知', '外部維運生命週期通知', 'Lifecycle Notification Webhooks', 'ライフサイクル通知 Webhook', '수명 주기 알림 Webhook'],
  cache: ['缓存容量与熔断保护', '快取容量與熔斷保護', 'Cache Capacity & Circuit Bypass', 'キャッシュ容量と遮断保護', '캐시 용량 및 서킷 보호'],
  http: ['HTTP 请求体大小限制', 'HTTP 請求體大小限制', 'HTTP Request Body Limits', 'HTTP リクエストサイズ上限', 'HTTP 요청 본문 크기 제한'],
  upload: ['媒体分片与上传配额', '媒體分片與上傳配額', 'Media Multipart & Upload Quotas', 'メディア分割・アップロード上限', '미디어 멀티파트 및 업로드 할당량'],
  qos: ['后台传输带宽限速 (QoS)', '背景傳輸頻寬限速 (QoS)', 'Background Transfer Bandwidth QoS', '背景転送帯域制御 (QoS)', '백그라운드 전송 대역폭 제어 (QoS)'],
  jobs: ['异步任务保留与重试', '非同步任務保留與重試', 'Async Job Retention & Retries', '非同期ジョブ保持・再試行', '비동기 작업 보관 및 재시도'],
  outbox: ['事务发件箱自适应退避', '交易發件匣自適應退避', 'Adaptive Outbox Poll Backoff', 'Outbox 適応型ポーリング退避', '적응형 아웃박스 폴링 백오프'],
  ilm: ['数据冷热分层与审计归档', '資料冷熱分層與稽核封存', 'Cold Archiving & Data Tiering', 'コールドアーカイブとデータ階層化', '콜드 아카이브 및 데이터 계층화'],
  backup: ['全景备份与保留策略', '全景備份與保留策略', 'Panoramic Backup & Retention', 'パノラマバックアップと保持設定', '파노라마 백업 및 보관 설정'],
}

/**
 * High-precision 5-locale field title overrides for exact field keys and compound domain terms.
 */
const EXACT_FIELD_LABELS: Readonly<Record<string, FiveLang>> = {
  preventSelfLockout: ['禁止对当前登录账号执行自我失能处置与降权', '禁止對目前登入帳號執行自我失能處置與降權', 'Prevent Self-Disabling Actions & Role Removal', '自分自身への制限・追悼化・降格を禁止', '본인 계정에 대한 제한·추모화·권한 축소 금지'],
  minActiveSuperAdmins: ['全站最少保留正常活跃超级管理员人数', '全站最少保留正常活躍超級管理員人數', 'Minimum Active Super Administrators Quorum', '最低維持する有効な最高管理者数', '최소 유지 활성 최고 관리자 수'],
  protectSystemRoles: ['保护系统内置基础角色免遭误删 (super_admin / admin / user)', '保護系統內建基礎角色免遭誤刪 (super_admin / admin / user)', 'Protect Built-In System Roles from Deletion', '組み込みシステムロールの削除を保護', '시스템 기본 역할 삭제 보호'],
  enforcePrivilegeHierarchy: ['强制执行超管与普通管理员权限层级隔离', '強制執行超管與一般管理員權限層級隔離', 'Enforce Super-Admin Privilege Hierarchy', '最高管理者と一般管理者の権限階層を強制', '최고 관리자와 일반 관리자 권한 계층 강제'],
  adminTargetActionPolicy: ['针对持有管理角色账号的处罚与纪念化前置策略', '針對持有管理角色帳號的處罰與紀念化前置策略', 'Prerequisite Policy for Actions on Admin Accounts', '管理ロール保有アカウントへの処置前提ポリシー', '관리 역할 보유 계정 제재 사전 정책'],
  requireMemorialReason: ['设为纪念账号时强制要求填写核验与审计原因', '設為紀念帳號時強制要求填寫查核與稽核原因', 'Require Audit Reason When Memorializing Accounts', '追悼アカウント移行時に監査理由の記入を必須化', '추모 계정 전환 시 감사 사유 입력 필수화'],
  enabled: ['启用该模块功能', '啟用該模組功能', 'Enable Module', '機能を有効化', '모듈 기능 활성화'],
  default_feed_url: ['默认更新索引入口 URL', '預設更新索引入口 URL', 'Default Update Index Entry URL', '既定の更新インデックス URL', '기본 업데이트 인덱스 진입 URL'],
  per_url_retry_attempts: ['单镜像下载地址重试次数', '單鏡像下載位址重試次數', 'Retry Attempts per Candidate URL', '候補 URL あたりの再試行回数', '후보 URL당 재시도 횟수'],
  automationMode: ['自动更新巡检与执行模式', '自動更新巡檢與執行模式', 'Automated Update Execution Mode', '自動更新の実行モード', '자동 업데이트 실행 모드'],
  autoCheckIntervalSeconds: ['后台自动检查更新周期（0 为关闭）', '背景自動檢查更新週期（0 為關閉）', 'Background Update Check Interval (0 to Disable)', '自動更新チェック間隔（0 で無効）', '백그라운드 업데이트 확인 주기 (0은 비활성화)'],
  autoCheckJitterSeconds: ['后台检查随机抖动上限', '背景檢查隨機抖動上限', 'Background Check Random Jitter Cap', '自動チェックのランダムジッター上限', '백그라운드 확인 랜덤 지터 상한'],
  maintenanceWindowCron: ['自动切换允许维护窗口 Cron 表达式（5 段）', '自動切換允許維護視窗 Cron 表達式（5 段）', 'Maintenance Window 5-Field Cron Expression', '自動切替を許可する保守ウィンドウ Cron 式', '유지보수 창 5필드 Cron 표현식'],
  maintenanceWindowDurationMinutes: ['单次维护窗口持续时长', '單次維護視窗持續時長', 'Maintenance Window Duration', '保守ウィンドウの継続時間', '유지보수 창 지속 시간'],
  respectRolloutPolicy: ['遵循更新源灰度放量比例策略', '遵循更新源灰度放量比例策略', 'Respect Release Percentage Rollout Policy', '段階的ロールアウト比率ポリシーを遵守', '릴리스 단계적 롤아웃 비율 정책 준수'],
  requireFeedExpiry: ['强制要求更新索引携带 expiresAt 有效期', '強制要求更新索引攜帶 expiresAt 效期', 'Require Update Index expiresAt Timestamp', '更新インデックスの expiresAt 指定を必須化', '업데이트 인덱스 expiresAt 타임스탬프 필수화'],
  defaultBundleRetainGenerations: ['托管静态目录默认保留历史世代数', '託管靜態目錄預設保留歷史世代數', 'Default Retained Hosted Bundle Generations', 'ホスト済み静的バンドルの既定保持世代数', '호스팅 정적 번들 기본 보관 세대 수'],
  defaultScriptTimeoutSeconds: ['自定义生命周期脚本默认执行超时', '自訂生命週期腳本預設執行逾時', 'Default Custom Lifecycle Script Timeout', 'カスタムスクリプトの既定タイムアウト', '사용자 지정 수명 주기 스크립트 기본 타임아웃'],
  webhookTimeoutSeconds: ['出站更新与通知 Webhook 单次请求超时', '出站更新與通知 Webhook 單次請求逾時', 'Outbound Update & Notification Webhook Timeout', '送信 Webhook リクエストのタイムアウト', '아웃바운드 Webhook 요청 타임아웃'],
  defaultPhaseLeaseSeconds: ['远端异步更新阶段默认租约时长', '遠端非同步更新階段預設租約時長', 'Default Remote Execution Phase Lease TTL', 'リモート更新フェーズの既定リース期間', '원격 실행 단계 기본 임대 유효 시간'],
  convergenceTimeoutSeconds: ['远端目标探活与版本收敛总超时', '遠端目標探活與版本收斂總逾時', 'Remote Target Version Convergence Timeout', 'リモートターゲット収束の全体タイムアウト', '원격 대상 버전 수렴 전체 타임아웃'],
  convergencePollIntervalSeconds: ['远端目标状态与版本主动轮询间隔', '遠端目標狀態與版本主動輪詢間隔', 'Remote Status & Version Probe Poll Interval', 'リモート状態・バージョン確認ポーリング間隔', '원격 상태 및 버전 프로브 폴링 간격'],
  rollbackOnTargetFailure: ['任一批次目标失败时自动逆序回滚已切换目标', '任一批次目標失敗時自動逆序回滾已切換目標', 'Auto-Rollback Applied Targets on Batch Failure', 'バッチ失敗時に適用済みターゲットを自動ロールバック', '배치 실패 시 적용된 대상 자동 역순 롤백'],
  notifyWebhookUrl: ['运维生命周期状态通知 Webhook URL', '維運生命週期狀態通知 Webhook URL', 'Operations Lifecycle Notification Webhook URL', '運用ライフサイクル通知 Webhook URL', '운영 수명 주기 알림 Webhook URL'],
  notifyEvents: ['触发外部通知的生命周期事件列表', '觸發外部通知的生命週期事件清單', 'Lifecycle Events Triggering Webhook Notifications', '外部通知を送信するライフサイクルイベント一覧', '외부 알림을 발송할 수명 주기 이벤트 목록'],
  dryRun: ['仅演练不实际删除 (Dry-Run)', '僅演練不實際刪除 (Dry-Run)', 'Dry-Run Simulation Mode', 'ドライラン（削除せず検証のみ）', '시뮬레이션 모드 (실제 삭제 안 함)'],
  rollupIntervalMinutes: ['统计指标聚合周期', '統計指標聚合週期', 'Metrics Rollup Interval', '統計ロールアップ間隔', '통계 지표 집계 주기'],
  rawEventRetentionDays: ['原始埋点事件保留天数', '原始埋點事件保留天數', 'Raw Event Retention Period', '生イベント保持日数', '원시 이벤트 보관 일수'],
  maxQueryRangeDays: ['单次查询最大时间跨度', '單次查詢最大時間跨度', 'Maximum Query Time Span', '最大クエリ期間', '최대 조회 기간'],
  moderationSlaTargetSeconds: ['审核 SLA 达标目标耗时', '審核 SLA 達標目標耗時', 'Moderation SLA Target Latency', '審査 SLA 目標応答時間', '검토 SLA 목표 처리 시간'],
  cacheTTLSeconds: ['结果缓存有效时长', '結果快取有效時長', 'Result Cache TTL', 'キャッシュ有効時間', '결과 캐시 유효 시간'],
  trendingCacheTtlSeconds: ['热榜结果缓存有效时长', '熱榜結果快取有效時長', 'Trending Leaderboard Cache TTL', 'トレンドキャッシュ有効時間', '트렌드 캐시 유효 시간'],
  graceHours: ['孤儿文件回收宽限期', '孤兒檔案回收寬限期', 'Orphan Cleanup Grace Period', '孤立ファイル削除猶予時間', '고아 파일 정리 유예 시간'],
  batchLimit: ['单轮批处理最大扫描条数', '單輪批處理最大掃描筆數', 'Single-Batch Scan Limit', '1バッチあたり最大処理件数', '단일 배치 최대 처리 건수'],
  minObjectAgeHours: ['对象最小存活保护时长', '物件最小存活保護時長', 'Minimum Object Age Guard', 'オブジェクト最小経過時間', '객체 최소 경과 보호 시간'],
  maxPageSize: ['单页查询最大返回条数', '單頁查詢最大返回筆數', 'Maximum Query Page Size', '1ページ最大取得件数', '페이지당 최대 조회 건수'],
  maxExportRecords: ['单次流式导出最大记录数', '單次串流匯出最大記錄數', 'Maximum Stream Export Records', '1回あたり最大エクスポート件数', '단일 내보내기 최대 레코드 수'],
  defaultWindowDays: ['默认检索时间窗口', '預設檢索時間視窗', 'Default Query Window', '既定の検索期間', '기본 조회 기간'],
  maxWindowDays: ['最大检索时间窗口', '最大檢索時間視窗', 'Maximum Query Window', '最大の検索期間', '최대 조회 기간'],
  stores_json: ['物理存储节点拓扑定义', '物理儲存節點拓撲定義', 'Physical Storage Nodes Definition', '物理ストレージノード定義', '물리 스토리지 노드 정의'],
  bindings_json: ['逻辑存储角色绑定矩阵', '邏輯儲存角色綁定矩陣', 'Logical Storage Role Bindings', '論理ストレージロール割当', '논리 스토리지 역할 바인딩'],
  cluster_mode: ['集群高可用运行模式', '叢集高可用運行模式', 'Cluster Operating Mode', 'クラスタ動作モード', '클러스터 운영 모드'],
  hsts: ['HTTP 严格传输安全头 (HSTS)', 'HTTP 嚴格傳輸安全標頭 (HSTS)', 'Strict-Transport-Security (HSTS)', 'HSTS ヘッダー値', 'HSTS 보안 헤더 값'],
  frameOptions: ['防点击劫持嵌套策略 (X-Frame-Options)', '防點擊劫持巢狀策略 (X-Frame-Options)', 'Frame Embedding Policy (X-Frame-Options)', 'フレーム埋め込み制限 (X-Frame-Options)', '프레임 임베딩 정책 (X-Frame-Options)'],
  referrerPolicy: ['跨站来源引荐策略 (Referrer-Policy)', '跨站來源引薦策略 (Referrer-Policy)', 'Referrer Header Policy', 'リファラー送信ポリシー', '리퍼러 전송 정책'],
  permissionsPolicy: ['浏览器敏感特性权限策略 (Permissions-Policy)', '瀏覽器敏感特性權限策略 (Permissions-Policy)', 'Browser Permissions Policy', 'ブラウザ機能権限ポリシー', '브라우저 권한 정책'],
}

/**
 * Multi-locale semantic token dictionary so all 215+ camelCase / snake_case keys across
 * all 49 namespaces compose into natural human-readable labels in all 5 locales.
 */
const TOKEN_PHRASES: Readonly<Record<string, FiveLang>> = {
  max: ['最大', '最大', 'Max', '最大', '최대'],
  min: ['最小', '最小', 'Min', '最小', '최소'],
  default: ['默认', '預設', 'Default', '既定の', '기본'],
  allow: ['允许', '允許', 'Allow', '許可：', '허용: '],
  allowed: ['允许的', '允許的', 'Allowed', '許可された', '허용된'],
  blocked: ['封禁的', '封禁的', 'Blocked', '遮断された', '차단된'],
  reserved: ['系统保留', '系統保留', 'Reserved', '予約済み', '예약된'],
  require: ['强制要求', '強制要求', 'Require', '必須：', '필수: '],
  requires: ['要求', '要求', 'Requires', '要件：', '요구: '],
  auto: ['自动', '自動', 'Auto', '自動', '자동'],
  suppress: ['免除', '免除', 'Suppress', '非表示：', '제외: '],
  degrade: ['故障降级', '故障降級', 'Fallback', '縮退：', '폴백: '],
  to: ['至', '至', 'to', '先', '대상 '],
  local: ['本地引擎', '本機引擎', 'Local', 'ローカル', '로컬'],
  per: ['每', '每', 'per', 'あたり', '당 '],
  user: ['用户', '使用者', 'User', 'ユーザー', '사용자'],
  account: ['账号', '帳號', 'Account', 'アカウント', '계정'],
  creator: ['创作者', '創作者', 'Creator', '投稿者', '크리에이터'],
  guest: ['访客', '訪客', 'Guest', 'ゲスト', '게스트'],
  viewer: ['观众', '觀眾', 'Viewer', '視聴者', '시청자'],
  video: ['视频', '影片', 'Video', '動画', '동영상'],
  part: ['分P', '分P', 'Part', 'パート', '파트'],
  work: ['作品', '作品', 'Work', '作品', '작품'],
  works: ['作品数', '作品數', 'Works', '作品数', '작품 수'],
  entry: ['词条', '詞條', 'Entry', '項目', '항목'],
  entries: ['投稿数', '投稿數', 'Entries', '応募数', '참가 수'],
  circle: ['圈子', '圈子', 'Circle', 'サークル', '서클'],
  circles: ['圈子数', '圈子數', 'Circles', 'サークル数', '서클 수'],
  flairs: ['身份标签数', '身分標籤數', 'Flairs', 'フレア数', '플레어 수'],
  topic: ['话题', '話題', 'Topic', 'トピック', '토픽'],
  topics: ['话题数', '話題數', 'Topics', 'トピック数', '토픽 수'],
  tag: ['标签', '標籤', 'Tag', 'タグ', '태그'],
  tags: ['标签数', '標籤數', 'Tags', 'タグ数', '태그 수'],
  question: ['问题', '問題', 'Question', '質問', '질문'],
  questions: ['题目数', '題目數', 'Questions', '設問数', '문항 수'],
  poll: ['投票', '投票', 'Poll', '投票', '투표'],
  options: ['选项数', '選項數', 'Options', '選択肢数', '선택지 수'],
  debate: ['辩论', '辯論', 'Debate', 'ディベート', '토론'],
  comment: ['评论', '評論', 'Comment', 'コメント', '댓글'],
  switch: ['切换', '切換', 'Switch', '切替', '전환'],
  cooldown: ['冷却时长', '冷卻時長', 'Cooldown', 'クールダウン', '쿨타임'],
  form: ['表单', '表單', 'Form', 'フォーム', '폼'],
  export: ['导出', '匯出', 'Export', 'エクスポート', '내보내기'],
  rows: ['行数', '列數', 'Rows', '行数', '행 수'],
  csv: ['CSV ', 'CSV ', 'CSV ', 'CSV ', 'CSV '],
  remix: ['二创共创', '二創共創', 'Remix', 'リミックス', '리믹스'],
  depth: ['层级深度', '層級深度', 'Depth', '階層深さ', '계층 깊이'],
  high: ['高', '高', 'High', '高', '고'],
  low: ['低', '低', 'Low', '低', '저'],
  quality: ['质量', '品質', 'Quality', '品質', '품질'],
  upvote: ['点赞', '按讚', 'Upvote', '高評価', '추천'],
  downvote: ['点踩', '倒讚', 'Downvote', '低評価', '비추천'],
  downvotes: ['点踩数', '倒讚數', 'Downvotes', '低評価数', '비추천 수'],
  threshold: ['触发阈值', '觸發閾值', 'Threshold', '閾値', '임계치'],
  thresholds: ['阶梯阈值', '階梯閾值', 'Thresholds', '閾値一覧', '임계치 목록'],
  advanced: ['高级', '進階', 'Advanced', '高度', '고급'],
  script: ['脚本弹幕', '腳本彈幕', 'Script', 'スクリプト', '스크립트'],
  protected: ['保护', '保護', 'Protected', '保護', '보호'],
  subtitle: ['字幕', '字幕', 'Subtitle', '字幕', '자막'],
  quota: ['配额', '配額', 'Quota', 'クォータ', '할당량'],
  standard: ['普通', '一般', 'Standard', '標準', '표준'],
  pool: ['池', '池', 'Pool', 'プール', '풀'],
  limit: ['上限', '上限', 'Limit', '上限', '상한'],
  roles: ['角色列表', '角色清單', 'Roles', 'ロール一覧', '역할 목록'],
  cf: ['协同过滤', '協同過濾', 'Collaborative Filtering', '協調フィルタ', '협업 필터링'],
  hot: ['热度', '熱度', 'Hotness', '熱量', '인기도'],
  gravity: ['衰减重力系数', '衰減重力係數', 'Decay Gravity', '減衰重力係数', '감쇠 중력 계수'],
  view: ['播放', '播放', 'View', '再生', '조회'],
  like: ['点赞', '按讚', 'Like', 'いいね', '좋아요'],
  coin: ['投币', '投幣', 'Coin', 'コイン', '코인'],
  coins: ['硬币数', '硬幣數', 'Coins', 'コイン数', '코인 수'],
  favorite: ['收藏', '收藏', 'Favorite', 'お気に入り', '즐겨찾기'],
  repost: ['转发', '轉發', 'Repost', 'リポスト', '리포스트'],
  weight: ['权重', '權重', 'Weight', '重み', '가중치'],
  author: ['作者', '作者', 'Author', '投稿者', '작성자'],
  scatter: ['打散间隔', '打散間隔', 'Scatter', '分散', '분산'],
  window: ['窗口', '視窗', 'Window', 'ウィンドウ', '윈도우'],
  exposure: ['曝光', '曝光', 'Exposure', '露出', '노출'],
  dedupe: ['去重周期', '去重週期', 'Deduplication', '重複排除', '중복 제거'],
  cold: ['冷', '冷', 'Cold', 'コールド', '콜드'],
  start: ['启动', '啟動', 'Start', 'スタート', '스타트'],
  followers: ['粉丝数', '粉絲數', 'Followers', 'フォロワー数', '팔로워 수'],
  follower: ['粉丝', '粉絲', 'Follower', 'フォロワー', '팔로워'],
  share: ['流量占比', '流量佔比', 'Traffic Share', '配分比率', '트래픽 비율'],
  geo: ['地理位置', '地理位置', 'Geo', '位置情報', '위치'],
  precision: ['精度等级', '精度等級', 'Precision', '精度', '정밀도'],
  instance: ['本站实例', '本站實例', 'Instance', '自インスタンス', '인스턴스'],
  domain: ['主域名', '主網域', 'Domain', 'ドメイン', '도메인'],
  domains: ['域名名单', '網域名單', 'Domains', 'ドメイン一覧', '도메인 목록'],
  atproto: ['ATProto 协议', 'ATProto 協定', 'ATProto', 'ATProto', 'ATProto'],
  inbox: ['收件箱', '收件匣', 'Inbox', '受信箱', '수신함'],
  body: ['正文负载', '內文負載', 'Body', '本文', '본문'],
  http: ['HTTP ', 'HTTP ', 'HTTP ', 'HTTP ', 'HTTP '],
  signature: ['数字签名', '數位簽章', 'Signature', '署名', '서명'],
  celebrity: ['高频大V', '高頻大V', 'High-Follower Creator', '大規模投稿者', '대형 크리에이터'],
  fanout: ['分发扇出', '分發扇出', 'Fanout', 'ファンアウト', '팬아웃'],
  batch: ['单批处理', '單批處理', 'Batch', 'バッチ', '배치'],
  chunk: ['分块', '分塊', 'Chunk', 'チャンク', '청크'],
  size: ['大小', '大小', 'Size', 'サイズ', '크기'],
  unread: ['未读消息', '未讀訊息', 'Unread', '未読', '미읽음'],
  count: ['数量', '數量', 'Count', '件数', '개수'],
  retention: ['保留期', '保留期', 'Retention', '保持期間', '보관 기간'],
  level: ['等级', '等級', 'Level', 'レベル', '레벨'],
  exp: ['经验值', '經驗值', 'EXP', '経験値', '경험치'],
  action: ['行为动作', '行為動作', 'Action', 'アクション', '액션'],
  actions: ['动作集合', '動作集合', 'Actions', '対象アクション', '대상 액션'],
  daily: ['每日', '每日', 'Daily', '日次', '일일'],
  caps: ['封顶上限', '封頂上限', 'Caps', '上限値', '상한선'],
  cap: ['上限', '上限', 'Cap', '上限', '상한'],
  requirements: ['门槛要求', '門檻要求', 'Requirements', '必要条件', '요구 조건'],
  quiz: ['入站答题', '入站答題', 'Entrance Quiz', '入会クイズ', '가입 퀴즈'],
  pass: ['通关及格', '通關及格', 'Passing', '合格', '통과'],
  score: ['分值', '分值', 'Score', 'スコア', '점수'],
  duration: ['持续时长', '持續時長', 'Duration', '制限時間', '지속 시간'],
  reward: ['奖励', '獎勵', 'Reward', '報酬', '보상'],
  checkin: ['每日签到', '每日簽到', 'Check-In', 'チェックイン', '출석 체크'],
  base: ['基础', '基礎', 'Base', '基本', '기본'],
  streak: ['连续签到', '連續簽到', 'Streak', '連続達成', '연속 출석'],
  bonus: ['额外加成', '額外加成', 'Bonus', 'ボーナス', '보너스'],
  milestone7: ['7日里程碑', '7日里程碑', '7-Day Milestone', '7日達成', '7일 달성'],
  milestone30: ['30日里程碑', '30日里程碑', '30-Day Milestone', '30日達成', '30일 달성'],
  retroactive: ['补签', '補簽', 'Retroactive Check-In', '補填チェックイン', '소급 출석'],
  card: ['补签卡', '補簽卡', 'Card', 'カード', '카드'],
  cost: ['消耗费用', '消耗費用', 'Cost', '消費コスト', '소모 비용'],
  rename: ['修改昵称', '修改暱稱', 'Nickname Change', '改名', '닉네임 변경'],
  fanclub: ['粉丝团', '粉絲團', 'Fanclub', 'ファンクラブ', '팬클럽'],
  intimacy: ['亲密度', '親密度', 'Intimacy', '親密度', '친밀도'],
  inactivity: ['未活跃', '未活躍', 'Inactivity', '非アクティブ', '비활성'],
  decay: ['衰减', '衰減', 'Decay', '減衰', '감쇠'],
  amount: ['数值', '數值', 'Amount', '量', '수치'],
  driver: ['驱动引擎', '驅動引擎', 'Driver', 'ドライバー', '드라이버'],
  site: ['站点', '站點', 'Site', 'サイト', '사이트'],
  key: ['密钥', '金鑰', 'Key', 'キー', '키'],
  keys: ['公钥集', '公鑰集', 'Keys', '鍵一覧', '키 목록'],
  secret: ['服务端私钥', '伺服端私鑰', 'Secret', 'シークレット', '시크릿'],
  verify: ['核验接口', '核驗介面', 'Verification', '検証', '검증'],
  url: ['地址 URL', '位址 URL', 'URL', 'URL', 'URL'],
  endpoint: ['服务端点地址', '服務端點位址', 'Endpoint URL', 'エンドポイント', '엔드포인트'],
  api: ['API ', 'API ', 'API ', 'API ', 'API '],
  model: ['推理模型标识', '推理模型標識', 'Model Name', 'モデル名', '모델명'],
  dimensions: ['向量维度', '向量維度', 'Vector Dimensions', '次元数', '벡터 차원'],
  mmdb: ['MMDB 地域库', 'MMDB 地域庫', 'MMDB Database', 'MMDB ファイル', 'MMDB 데이터베이스'],
  path: ['文件路径', '檔案路徑', 'File Path', 'ファイルパス', '파일 경로'],
  bearer: ['Bearer 鉴权', 'Bearer 鑑權', 'Bearer', 'Bearer ', 'Bearer '],
  token: ['访问令牌', '存取權杖', 'Token', 'トークン', '토큰'],
  tokens: ['令牌数', '權杖數', 'Tokens', 'トークン数', '토큰 수'],
  host: ['服务器主机', '伺服器主機', 'Host', 'ホスト名', '호스트'],
  hosts: ['主持人名额', '主持人名額', 'Hosts', 'ホスト数', '호스트 수'],
  port: ['通信端口', '通訊連接埠', 'Port', 'ポート番号', '포트'],
  username: ['登录账号', '登入帳號', 'Username', 'ユーザー名', '사용자명'],
  password: ['认证密码', '認證密碼', 'Password', 'パスワード', '비밀번호'],
  from: ['发信人邮箱', '發信人信箱', 'Sender Address', '送信元アドレス', '발신자 주소'],
  ffmpeg: ['FFmpeg ', 'FFmpeg ', 'FFmpeg ', 'FFmpeg ', 'FFmpeg '],
  ffprobe: ['FFprobe ', 'FFprobe ', 'FFprobe ', 'FFprobe ', 'FFprobe '],
  bin: ['可执行文件路径', '可執行檔案路徑', 'Binary Path', '実行バイナリパス', '실행 파일 경로'],
  pixels: ['像素上限', '像素上限', 'Pixels', 'ピクセル数', '픽셀 수'],
  threads: ['并发工作线程数', '並行工作執行緒數', 'Worker Threads', '並列スレッド数', '작업 스레드 수'],
  mode: ['运行模式', '運行模式', 'Mode', '動作モード', '운영 모드'],
  feed_url: ['发布源 URL', '發佈源 URL', 'Feed URL', 'フィード URL', '피드 URL'],
  trusted: ['受信任', '受信任', 'Trusted', '信頼済み', '신뢰된'],
  public: ['公开', '公開', 'Public', '公開', '공개'],
  private: ['私网/私钥', '私網/私鑰', 'Private', '秘密', '비공개'],
  cidrs: ['网段白名单 (CIDR)', '網段白名單 (CIDR)', 'CIDR Ranges', 'CIDR 範囲', 'CIDR 대역'],
  insecure: ['非加密明文', '非加密明文', 'Insecure', '非暗号化', '비보안'],
  bundle: ['包标识/包体积', '套件標識/體積', 'Bundle', 'バンドル', '번들'],
  region: ['云服务区域', '雲服務區域', 'Cloud Region', 'リージョン', '클라우드 리전'],
  access: ['访问凭证', '存取憑證', 'Access', 'アクセス', '액세스'],
  id: ['标识 ID', '標識 ID', 'ID', 'ID', 'ID'],
  resource: ['密钥资源', '金鑰資源', 'Resource', 'リソース', '리소스'],
  bindings: ['绑定映射', '綁定映射', 'Bindings', 'バインディング', '바인딩'],
  cli: ['本地命令行', '本機命令列', 'Local CLI', 'ローカル CLI', '로컬 CLI'],
  timeout: ['超时时间', '逾時時間', 'Timeout', 'タイムアウト', '타임아웃'],
  vapid: ['VAPID ', 'VAPID ', 'VAPID ', 'VAPID ', 'VAPID '],
  subject: ['联系主体 (mailto/URL)', '聯絡主體 (mailto/URL)', 'Contact Subject', '連絡先 Subject', '연락처 주체'],
  apns: ['APNs ', 'APNs ', 'APNs ', 'APNs ', 'APNs '],
  team: ['开发者团队', '開發者團隊', 'Team', 'チーム', '팀'],
  auth: ['鉴权证书', '鑑權憑證', 'Auth', '認証', '인증'],
  pem: ['PEM 证书内容', 'PEM 憑證內容', 'PEM Key', 'PEM 鍵', 'PEM 키'],
  production: ['正式生产环境', '正式生產環境', 'Production Environment', '本番環境モード', '프로덕션 환경'],
  fcm: ['FCM ', 'FCM ', 'FCM ', 'FCM ', 'FCM '],
  project: ['项目', '專案', 'Project', 'プロジェクト', '프로젝트'],
  client: ['服务账号客户端', '服務帳號客戶端', 'Service Account', 'サービスアカウント', '서비스 계정'],
  email: ['邮箱地址', '信箱位址', 'Email', 'メールアドレス', '이메일'],
  watch: ['观看/稍后再看', '觀看/稍後再看', 'Watch', '視聴', '시청'],
  later: ['稍后再看', '稍後再看', 'Later', '後で見る', '나중에 보기'],
  items: ['条目数', '項目數', 'Items', '件数', '항목 수'],
  remove: ['自动移除', '自動移除', 'Remove', '自動削除', '자동 제거'],
  bookmarks: ['书签收藏', '書籤收藏', 'Bookmarks', 'ブックマーク', '북마크'],
  case: ['审核案件', '審核案件', 'Case', '審査案件', '심사 케이스'],
  lease: ['锁定租约', '鎖定租約', 'Lease', 'リース時間', '임대 시간'],
  resolve: ['结案处置', '結案處置', 'Resolve', '処理', '처리'],
  escalation: ['升级复核', '升級複核', 'Escalation', 'エスカレーション', '상위 이관'],
  qa: ['质检抽样', '質檢抽樣', 'QA', '品質監査', '품질 검수'],
  sampling: ['抽检', '抽檢', 'Sampling', 'サンプリング', '샘플링'],
  rate: ['比例', '比例', 'Rate', '率', '비율'],
  credit: ['社区信用分', '社群信用分', 'Credit', '信用スコア', '신용 점수'],
  initial: ['初始默认', '初始預設', 'Initial', '初期', '초기'],
  recovery: ['自然恢复', '自然恢復', 'Recovery', '回復', '회복'],
  points: ['分值', '分值', 'Points', 'ポイント', '포인트'],
  appeal: ['处罚申诉', '處罰申訴', 'Appeal', '異議申立', '이의 신청'],
  jury: ['风纪众裁', '風紀眾裁', 'Jury', '陪審', '배심'],
  quorum: ['法定最少投票人数', '法定最少投票人數', 'Quorum', '定足数', '정족수'],
  consensus: ['裁决共识通过率', '裁決共識通過率', 'Consensus', '合意比率', '합의 비율'],
  ratio: ['比例阈值', '比例閾值', 'Ratio', '比率', '비율'],
  note: ['社区背景附注', '社群背景附註', 'Community Note', 'コミュニティノート', '커뮤니티 노트'],
  raters: ['评级人数', '評級人數', 'Raters', '評価者数', '평가자 수'],
  helpful: ['有帮助认可', '有幫助認可', 'Helpful', '有益評価', '유익함 평가'],
  cluster: ['跨阵营聚类', '跨陣營聚類', 'Cross-Cluster', 'クラスタ横断', '교차 클러스터'],
  currency: ['结算货币代码', '結算貨幣代碼', 'Currency', '決済通貨', '정산 통화'],
  platform: ['平台抽成', '平台抽成', 'Platform', 'プラットフォーム', '플랫폼'],
  commission: ['佣金分成比例', '佣金分成比例', 'Commission', '手数料率', '수수료율'],
  charge: ['单笔充值/支付金额', '單筆儲值/支付金額', 'Charge Amount', '決済金額', '결제 금액'],
  sponsorship: ['充电赞助', '充電贊助', 'Sponsorship', 'スポンサー支援', '후원'],
  tiers: ['档位数量', '檔位數量', 'Tiers', 'ティア段数', '티어 단계 수'],
  grace: ['宽限期', '寬限期', 'Grace Period', '猶予期間', '유예 기간'],
  incentive: ['创作激励', '創作激勵', 'Incentive', '創作奨励', '창작 인센티브'],
  period: ['结算周期', '結算週期', 'Period', '期間', '주기'],
  interaction: ['互动活跃', '互動活躍', 'Interaction', 'インタラクション', '상호작용'],
  callback: ['支付回调', '支付回呼', 'Webhook Callback', 'コールバック', '콜백'],
  refund: ['退款', '退款', 'Refund', '返金', '환불'],
  insufficient: ['余额不足', '餘額不足', 'Insufficient', '残高不足時', '잔액 부족 시'],
  earnings: ['收益抵扣', '收益抵扣', 'Earnings', '収益', '수익'],
  policy: ['处置策略', '處置策略', 'Policy', 'ポリシー', '정책'],
  fold: ['同类通知折叠', '同類通知摺疊', 'Notification Folding', '通知集約', '알림 묶음'],
  recent: ['最近触发', '最近觸發', 'Recent', '直近の', '최근'],
  actors: ['操作者头像数', '操作者頭像數', 'Actors', 'アクター数', '행위자 수'],
  digest: ['汇总摘要', '彙總摘要', 'Digest', 'ダイジェスト', '요약'],
  async: ['异步队列', '非同步佇列', 'Async Queue', '非同期キュー', '비동기 큐'],
  buffer: ['缓冲区', '緩衝區', 'Buffer', 'バッファ', '버퍼'],
  provider: ['服务提供方', '服務提供方', 'Provider', 'プロバイダー', '제공자'],
  name: ['显示名称', '顯示名稱', 'Display Name', '表示名', '표시 이름'],
  width: ['默认宽度', '預設寬度', 'Width', '幅', '너비'],
  height: ['默认高度', '預設高度', 'Height', '高さ', '높이'],
  origins: ['跨域来源白名单', '跨域來源白名單', 'Allowed Origins', 'オリジン一覧', '오리진 목록'],
  webhooks: ['Webhook 回调', 'Webhook 回呼', 'Webhooks', 'Webhook ', 'Webhook '],
  webhook: ['Webhook ', 'Webhook ', 'Webhook ', 'Webhook ', 'Webhook '],
  retries: ['失败重试次数', '失敗重試次數', 'Retries', '再試行回数', '재시도 횟수'],
  bots: ['机器人接入', '機器人接入', 'Bot Accounts', 'Bot 連携', '봇 연동'],
  feeds: ['RSS/Atom 订阅源', 'RSS/Atom 訂閱源', 'Syndication Feeds', '配信フィード', '신디케이션 피드'],
  placements: ['运营资源位', '營運資源位', 'Banner Placements', '運営枠', '운영 배너'],
  active: ['同时在线生效', '同時在線生效', 'Concurrent Active', '同時有効', '동시 활성'],
  popups: ['弹窗公告数', '彈窗公告數', 'Popups', 'ポップアップ数', '팝업 수'],
  support: ['客服支持', '客服支援', 'Support', 'サポート', '고객지원'],
  tickets: ['工单数量', '工單數量', 'Tickets', 'チケット数', '티켓 수'],
  day: ['天', '天', 'Day', '日', '일'],
  health: ['健康度探针', '健康度探針', 'Health Probe', 'ヘルスチェック', '헬스체크'],
  sample: ['采样', '取樣', 'Sample', 'サンプル', '샘플'],
  interval: ['间隔周期', '間隔週期', 'Interval', '間隔', '간격'],
  status: ['系统状态', '系統狀態', 'Status', 'ステータス', '상태'],
  degraded: ['判定降级', '判定降級', 'Degraded', '縮退判定', '성능 저하 판정'],
  latency: ['延迟阈值', '延遲閾值', 'Latency', '遅延時間', '지연 시간'],
  contest: ['征稿赛事', '徵稿賽事', 'Contest', 'コンテスト', '콘테스트'],
  rp: ['信赖方 (RP)', '信賴方 (RP)', 'Relying Party', 'RP ', '신뢰 당사자(RP)'],
  display: ['展示', '展示', 'Display', '表示', '표시'],
  credentials: ['绑定凭证数', '綁定憑證數', 'Credentials', '認証情報数', '자격 증명 수'],
  challenge: ['安全质询', '安全質詢', 'Challenge', 'チャレンジ', '챌린지'],
  verification: ['核验要求', '核驗要求', 'Verification', '本人確認要件', '검증 요구수준'],
  attestation: ['设备证明策略', '裝置證明策略', 'Attestation', 'アテステーション', '장치 증명'],
  preference: ['偏好', '偏好', 'Preference', '設定', '선호도'],
  discoverable: ['无账号名直登 (Discoverable)', '無帳號名直登 (Discoverable)', 'Discoverable Passkey', 'Discoverable ', '계정명 없는 간편'],
  login: ['登录', '登入', 'Sign-In', 'ログイン', '로그인'],
  expiry: ['有效过期时长', '有效過期時長', 'Expiry', '有効期限', '만료 기간'],
  last: ['最近', '最近', 'Last', '最終', '최근'],
  used: ['使用时间', '使用時間', 'Used', '利用時刻', '사용 시각'],
  flush: ['落库刷新间隔', '落庫刷新間隔', 'Flush Interval', '書込間隔', '플러시 주기'],
  scopes: ['授权权限域列表', '授權權限域清單', 'OAuth Scopes', '許可スコープ', '허용 스코프'],
  temp: ['临时', '臨時', 'Temporary', '一時', '임시'],
  ban: ['封禁期间', '封禁期間', 'Suspension', '凍結時', '정지 시'],
  cors: ['CORS ', 'CORS ', 'CORS ', 'CORS ', 'CORS '],
  security: ['安全头', '安全標頭', 'Security', 'セキュリティ', '보안'],
  header: ['响应头内容', '回應標頭內容', 'Header', 'ヘッダー', '헤더'],
  admission: ['注册准入', '註冊准入', 'Admission', '入会受付', '가입 허용'],
  festival: ['全站节庆氛围特效', '全站節慶氛圍特效', 'Sitewide Festival Theme', '季節イベント演出', '사이트 시즌 축제 효과'],
  kill: ['紧急熔断', '緊急熔斷', 'Kill', '緊急停止', '긴급 중지'],
  raffle: ['互动抽奖', '互動抽獎', 'Raffle', '抽選参加', '추첨 참가'],
  age: ['注册账龄', '註冊帳齡', 'Account Age', '登録経過', '가입 경과'],
  winners: ['中奖名额数', '中獎名額數', 'Winners', '当選者数', '당첨자 수'],
  airdrop: ['口令红包空投', '口令紅包空投', 'Airdrop', 'エアドロップ', '에어드롭'],
  passphrase: ['口令文本', '口令文字', 'Passphrase', '合言葉', '암호 문구'],
  length: ['字符长度', '字元長度', 'Length', '文字長', '글자 길이'],
  time: ['时光', '時光', 'Time', 'タイム', '타임'],
  capsule: ['胶囊', '膠囊', 'Capsule', 'カプセル', '캡슐'],
  content: ['内容正文', '內容內文', 'Content', 'コンテンツ', '콘텐츠'],
  future: ['未来预约开启跨度', '未來預約開啟跨度', 'Future Schedule Horizon', '未来開封日数', '미래 개봉 기간'],
  brand: ['花火品牌', '花火品牌', 'Brand', 'ブランド案件', '브랜드'],
  deal: ['商单', '商單', 'Deal', '案件', '협찬'],
  accept: ['自动确认验收', '自動確認驗收', 'Auto-Accept', '自動検収', '자동 검수 승인'],
  native: ['信息流原生', '資訊流原生', 'Native', 'ネイティブ', '네이티브'],
  ads: ['推广广告', '推廣廣告', 'Ads', '広告', '광고'],
  ad: ['推广位', '推廣位', 'Ad', '広告', '광고'],
  campaign: ['投放计划', '投放計畫', 'Campaign', 'キャンペーン', '캠페인'],
  review: ['人工审核', '人工審核', 'Review', '事前審査', '사전 검토'],
  inject: ['穿插注入间隔', '穿插注入間隔', 'Injection Cadence', '挿入間隔', '삽입 간격'],
  every: ['每隔', '每隔', 'Every', 'ごと（自然投稿', '매 '],
  n: ['', '', 'N', '', ''],
  organic: ['条自然内容', '筆自然內容', 'Organic Items', '件あたり）', '개 일반 콘텐츠당'],
  page: ['单页', '單頁', 'Page', '1ページ', '페이지'],
  total: ['总计', '總計', 'Total', '合計', '총합'],
  in: ['于', '於', 'in', 'での', ' '],
  youth: ['青少年模式', '青少年模式', 'Youth Mode', '青少年モード', '청소년 모드'],
  for: ['针对', '針對', 'for', '向け', '대상 '],
  vip: ['大会员 (VIP)', '大會員 (VIP)', 'VIP Members', 'VIP 会員', 'VIP 회원'],
  budget: ['投放预算', '投放預算', 'Budget', '予算', '예산'],
  cpm: ['千次曝光出价 (CPM)', '千次曝光出價 (CPM)', 'CPM Bid', 'CPM 単価', 'CPM 단가'],
  impression: ['曝光监测', '曝光監測', 'Impression', 'インプレッション', '노출 측정'],
  signing: ['防伪签名', '防偽簽章', 'Signing', '署名', '서명'],
  bounty: ['硬币悬赏', '硬幣懸賞', 'Bounty', 'コイン懸賞', '코인 현상금'],
  zero: ['零回答', '零回答', 'Zero', '該当なし時', '적격 답변 없을 시'],
  eligible: ['符合采纳条件', '符合採納條件', 'Eligible Answers', '適格回答', '채택 가능'],
  invitations: ['邀请回答人数', '邀請回答人數', 'Answer Invitations', '回答招待数', '답변 초대 수'],
  following: ['关注人数', '關注人數', 'Following', 'フォロー数', '팔로잉 수'],
  special: ['特别', '特別', 'Special', '特別', '특별'],
  whisper: ['悄悄', '悄悄', 'Whisper (Private)', 'こっそり', '비공개'],
  peer: ['共同关注同好', '共同關注同好', 'Mutual-Follow Peer', '共通フォロワー', '함께 아는 친구'],
  recommend: ['推荐列表', '推薦清單', 'Recommendation', 'おすすめ', '추천'],
  register: ['新账号注册', '新帳號註冊', 'Registration', '新規登録', '신규 가입'],
  fail: ['失败尝试', '失敗嘗試', 'Failed Attempts', '失敗回数', '실패 횟수'],
  burst: ['瞬时突发频次', '瞬時突發頻次', 'Burst Frequency', 'バースト頻度', '버스트 빈도'],
  always: ['始终强制核验', '始終強制核驗', 'Always Challenge', '常時検証する', '항상 검증할'],
  risk: ['综合风控', '綜合風控', 'Risk', 'リスク', '위험'],
  velocity: ['滑动速率统计', '滑動速率統計', 'Velocity', '頻度計測', '속도 측정'],
  ticket: ['通行票据', '通行票據', 'Pass Ticket', '通過チケット', '통과 티켓'],
  antifraud: ['反作弊识别', '反作弊識別', 'Anti-Fraud', '不正検知', '부정행위 탐지'],
  spike: ['异常流量暴增', '異常流量暴增', 'Traffic Spike', '異常急増', '비정상 급증'],
  multiplier: ['判定倍率', '判定倍率', 'Multiplier', '判定倍率', '판정 배수'],
  rollback: ['异常数据回滚', '異常資料回滾', 'Auto-Rollback', '自動ロールバック', '자동 롤백'],
  confidence: ['置信度阈值', '信賴度閾值', 'Confidence', '信頼度閾値', '신뢰도 임계치'],
  events: ['事件样本数', '事件樣本數', 'Events', 'イベント数', '이벤트 수'],
  bot: ['机器水军团伙', '機器水軍團夥', 'Bot Cluster', 'ボット集団', '봇 군집'],
  telemetry: ['风控遥测轨迹', '風控遙測軌跡', 'Telemetry', 'テレメトリ', '텔레메트리'],
  quarantine: ['高危隔离观察', '高危隔離觀察', 'Quarantine', '隔離保持', '격리 관찰'],
  embed: ['生成向量索引', '產生向量索引', 'Vector Embed', 'ベクトル生成', '벡터 임베딩'],
  on: ['于', '於', 'on', '時の', '시 '],
  index: ['入库索引阶段', '入庫索引階段', 'Indexing', 'インデックス登録', '색인 단계'],
  semantic: ['语义向量混合', '語義向量混合', 'Semantic Hybrid', '意味検索ブレンド', '시맨틱 혼합'],
  alpha: ['权重系数 (Alpha)', '權重係數 (Alpha)', 'Alpha Weight', '重み係数 (α)', '알파 가중치'],
  image: ['以图搜图视觉', '以圖搜圖視覺', 'Visual Image', '画像類似検索', '이미지 유사 검색'],
  distance: ['最大距离阈值', '最大距離閾值', 'Distance', '最大距離', '최대 거리'],
  half: ['半衰', '半衰', 'Half', '半減', '반감'],
  life: ['期', '期', 'Life', '期', '기'],
  board: ['热搜榜单', '熱搜榜單', 'Hot Leaderboard', '急上昇ランキング', '인기 차트'],
  history: ['搜索历史记录', '搜尋歷史記錄', 'Search History', '検索履歴', '검색 기록'],
  suggest: ['下拉联想词', '下拉聯想詞', 'Autocomplete', 'サジェスト候補', '자동완성 추천'],
  candidates: ['候选上限', '候選上限', 'Candidates', '候補数', '후보 수'],
  levenshtein: ['拼写纠错编辑', '拼寫糾錯編輯', 'Typo Levenshtein', 'スペル補正編集', '오타 교정 편집'],
  monthly: ['月度发放', '月度發放', 'Monthly Perk', '月次付与', '월간 지급'],
  coupon: ['满减优惠券面额', '滿減優惠券面額', 'Coupon Value', 'クーポン額', '쿠폰 금액'],
  bitrate: ['高码率画质', '高碼率畫質', 'High-Bitrate', '高ビットレート', '고비트레이트'],
  fps: ['帧率门槛 (FPS)', '幀率門檻 (FPS)', 'Frame Rate (FPS)', 'フレームレート (FPS)', '프레임레이트 (FPS)'],
  hdr: ['HDR 高动态范围画质', 'HDR 高動態範圍畫質', 'HDR Video', 'HDR 映像', 'HDR 화질'],
  paid: ['付费尊享内容', '付費尊享內容', 'Paid Content', '有料コンテンツ', '유료 콘텐츠'],
  mall: ['周边商城', '周邊商城', 'Merch Mall', 'グッズモール', '굿즈 몰'],
  co: ['联名企划', '聯名企劃', 'Co-Branded', 'コラボ企画', '콜라보'],
  split: ['分成比例', '分成比例', 'Revenue Split', '配分比率', '수익 배분율'],
  merch: ['实物周边库存', '實物周邊庫存', 'Merch Inventory', 'グッズ在庫', '굿즈 재고'],
  reservation: ['下单锁定保留', '下單鎖定保留', 'Order Hold', '注文確保', '주문 재고 선점'],
  showcase: ['橱窗推荐商品', '櫥窗推薦商品', 'Showcase Products', 'ショーケース商品', '쇼케이스 상품'],
  products: ['数量', '數量', 'Products', '商品数', '상품 수'],
  digital: ['数字藏品/虚拟商品', '數位商品', 'Digital Download', 'デジタル商品', '디지털 상품'],
  download: ['下载直链', '下載直鏈', 'Download Link', 'ダウンロード URL', '다운로드 링크'],
  draft: ['稿件草稿', '稿件草稿', 'Draft', '下書き', '초안'],
  versions: ['历史保留版本数', '歷史保留版本數', 'Saved Versions', '保存世代数', '보관 버전 수'],
  words: ['屏蔽词条数', '屏蔽詞條數', 'Blocked Words', 'NG ワード数', '차단 단어 수'],
  fingerprint: ['画面感知哈希指纹', '畫面感知雜湊指紋', 'Perceptual Fingerprint', '知覚ハッシュ指紋', '지각 해시 지문'],
  hamming: ['汉明距离容差', '漢明距離容差', 'Hamming Distance', 'ハミング距離', '해밍 거리'],
  experiment: ['A/B 封面标题实验', 'A/B 封面標題實驗', 'A/B Experiment', 'A/B テスト', 'A/B 실험'],
  create: ['自由创建', '自由建立', 'Create', '新規作成', '생성'],
  lock: ['保护锁定', '保護鎖定', 'Auto-Lock', '自動ロック', '자동 잠금'],
  usage: ['被引用次数', '被引用次數', 'Usage', '利用回数', '사용 횟수'],
  parent: ['父级分类', '父級分類', 'Parent', '親タグ', '상위 태그'],
  parents: ['多父级数量', '多父級數量', 'Parents', '親タグ数', '상위 태그 수'],
  subscriptions: ['关注订阅数', '關注訂閱數', 'Subscriptions', '購読数', '구독 수'],
  featured: ['精选推荐', '精選推薦', 'Featured', '注目ピックアップ', '추천 픽'],
  pinned: ['置顶展示', '置頂展示', 'Pinned', '固定表示', '상단 고정'],
  timeline: ['专题大事记时间线', '專題大事記時間線', 'Timeline', 'タイムライン', '타임라인'],
  text: ['文本内容', '文字內容', 'Text', 'テキスト', '텍스트'],
  supported: ['开放支持的', '開放支援的', 'Supported', '対応', '지원'],
  languages: ['目标语种列表', '目標語種清單', 'Languages', '言語一覧', '언어 목록'],
  handle: ['个性短链标识', '個性短鏈標識', 'Vanity Handle', 'カスタム ID ', '커스텀 핸들'],
  handles: ['短链词表', '短鏈詞表', 'Handles', 'ID 一覧', '핸들 목록'],
  hyphen: ['连字符 (-)', '連字號 (-)', 'Hyphen (-)', 'ハイフン (-)', '하이픈 (-)'],
  underscore: ['下划线 (_)', '底線 (_)', 'Underscore (_)', 'アンダースコア (_)', '밑줄 (_)'],
  change: ['修改变更', '修改變更', 'Change', '変更', '변경'],
  voucher: ['装扮兑换券', '裝扮兌換券', 'Cosmetic Voucher', '装飾バウチャー', '꾸미기 바우처'],
  pages: ['图片页数', '圖片頁數', 'Pages', 'ページ数', '페이지 수'],
  portfolio: ['单部画集作品', '單部畫集作品', 'Portfolio', '作品集', '포트폴리오'],
  manga: ['漫画', '漫畫', 'Manga', 'マンガ', '만화'],
  chapter: ['单话章节', '單話章節', 'Chapter', '1話', '단일 화'],
  original: ['原始无损', '原始無損', 'Original', 'オリジナル原画', '원본 파일'],
  file: ['文件体积', '檔案體積', 'File Size', 'ファイルサイズ', '파일 크기'],
  strip: ['自动剥离', '自動剝離', 'Strip', '自動除去：', '자동 제거: '],
  gps: ['GPS 拍摄坐标', 'GPS 拍攝座標', 'GPS Location', 'GPS 位置情報', 'GPS 위치 정보'],
  scrub: ['自动清洗', '自動清洗', 'Scrub', '自動消去：', '자동 삭제: '],
  exif: ['EXIF 相机参数', 'EXIF 相機參數', 'EXIF Metadata', 'EXIF カメラ情報', 'EXIF 메타데이터'],
  palette: ['主色调提取', '主色調擷取', 'Color Palette', 'カラーパレット抽出', '색상 팔레트 추출'],
  colors: ['色彩数量', '色彩數量', 'Colors', '色数', '색상 수'],
  moderation: ['先审后发复核', '先審後發複核', 'Pre-Moderation', '事前審査', '사전 검토'],
  sensitive: ['敏感标记内容', '敏感標記內容', 'Sensitive Works', 'センシティブ作品', '민감한 작품'],
  aigc: ['AI 生成内容 (AIGC)', 'AI 生成內容 (AIGC)', 'AI-Generated (AIGC)', 'AI 生成作品 (AIGC)', 'AI 생성 콘텐츠 (AIGC)'],
  filter: ['展示过滤', '展示過濾', 'Filter', 'フィルタ', '필터'],
  pending: ['待审核', '待審核', 'Pending', '未審査', '대기 중인'],
  proposals: ['修订提案数', '修訂提案數', 'Revision Proposals', '編集提案数', '수정 제안 수'],
  aliases: ['同义别名数', '同義別名數', 'Aliases', '別名エイリアス数', '별칭 수'],
  glossary: ['正文术语自动高亮', '內文術語自動高亮', 'Glossary Auto-Link', '用語集リンク', '용어집 자동 링크'],
  creation: ['新建申请', '新建申請', 'Creation', '新規作成', '신규 개설'],
  approval: ['审批准入', '審批准入', 'Approval', '承認', '승인'],
  rank: ['头衔等级', '頭銜等級', 'Rank', 'ランク', '등급'],
  ladder: ['阶梯配置', '階梯設定', 'Ladder', 'ラダー定義', '단계 정의'],
  realtime: ['实时统计', '即時統計', 'Realtime', 'リアルタイム', '실시간'],
}

const UNIT_SUFFIXES: ReadonlyArray<{
  readonly suffixRe: RegExp
  readonly unit: FiveLang
  readonly labelSuffix: FiveLang
}> = [
  { suffixRe: /(?:_minutes|Minutes)$/, unit: ['分钟', '分鐘', 'min', '分', '분'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_seconds|Seconds)$/, unit: ['秒', '秒', 'sec', '秒', '초'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_hours|Hours)$/, unit: ['小时', '小時', 'hr', '時間', '시간'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_days|Days)$/, unit: ['天', '天', 'days', '日', '일'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_ms|Ms)$/, unit: ['毫秒', '毫秒', 'ms', 'ミリ秒', 'ms'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_bytes|Bytes)$/, unit: ['字节', '位元組', 'bytes', 'バイト', '바이트'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_bps|Bps)$/, unit: ['‱ (bps)', '‱ (bps)', 'bps', 'bps', 'bps'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_cents|Cents)$/, unit: ['分', '分', 'cents', 'セント', '센트'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_percent|Percent)$/, unit: ['%', '%', '%', '%', '%'], labelSuffix: ['', '', '', '', ''] },
  { suffixRe: /(?:_runes|Runes)$/, unit: ['字符', '字元', 'chars', '文字', '자'], labelSuffix: ['', '', '', '', ''] },
]

function splitFieldTokens(key: string): string[] {
  const leaf = key.includes('.') ? key.split('.').pop()! : key
  return leaf
    .replace(/^cfg_/, '')
    .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1_$2')
    .toLowerCase()
    .split(/[_\s-]+/)
    .filter(Boolean)
}

export function resolveNamespaceTitle(namespace: string, locale: string): string {
  const meta = RUNTIME_NAMESPACE_CATALOG[namespace]
  if (meta) return pickLocale(meta.title, locale)
  return humanizeIdentifier(namespace)
}

export function resolveNamespaceSummary(namespace: string, locale: string): string {
  const meta = RUNTIME_NAMESPACE_CATALOG[namespace]
  return meta ? pickLocale(meta.summary, locale) : ''
}

export function resolveNamespaceCategory(namespace: string, owner?: string): RuntimeNamespaceCategory {
  const meta = RUNTIME_NAMESPACE_CATALOG[namespace]
  if (meta) return meta.category
  if (namespace.startsWith('integrations.') || owner?.startsWith('integrations.')) return 'integrations'
  if (namespace.startsWith('system.') || namespace.startsWith('platform.') || namespace.startsWith('security.') || owner?.startsWith('system.')) {
    return 'system'
  }
  return 'domains'
}

export function resolveNamespaceIcon(namespace: string): string {
  return RUNTIME_NAMESPACE_CATALOG[namespace]?.icon ?? 'sliders'
}

export function resolveOwnerLabel(owner: string | undefined, locale: string): string {
  if (!owner) {
    return pickLocale(['外部集成扩展', '外部整合擴充', 'Integration Extension', '外部連携拡張', '외부 연동 확장'], locale)
  }
  const direct = OWNER_LABELS[owner]
  if (direct) return pickLocale(direct, locale)
  if (owner.startsWith('integrations.')) {
    const sub = owner.slice('integrations.'.length)
    const nsMeta = RUNTIME_NAMESPACE_CATALOG[`integrations.${sub}`]
    if (nsMeta) return pickLocale(nsMeta.title, locale)
  }
  return humanizeIdentifier(owner)
}

export function resolveGroupLabel(group: string | undefined, locale: string, fallbackGeneral: string): string {
  if (!group) return fallbackGeneral
  const norm = group.trim().toLowerCase()
  const row = GROUP_LABELS[norm]
  if (row) return pickLocale(row, locale)
  return humanizeIdentifier(group)
}

export function detectFieldUnit(field: Pick<RuntimeConfigFieldSpec, 'key' | 'type'>, locale: string): string {
  if (field.type !== 'int' && field.type !== 'float') return ''
  const leaf = field.key.includes('.') ? field.key.split('.').pop()! : field.key
  for (const item of UNIT_SUFFIXES) {
    if (item.suffixRe.test(leaf)) {
      return pickLocale(item.unit, locale)
    }
  }
  if (/(?:Coins|_coins)$/.test(leaf)) {
    return pickLocale(['硬币', '硬幣', 'coins', 'コイン', '코인'], locale)
  }
  if (/(?:Exp|ExpReward|_exp)$/.test(leaf)) {
    return pickLocale(['经验', '經驗', 'EXP', 'EXP', 'EXP'], locale)
  }
  return ''
}

export function resolveFieldTitle(namespace: string, field: Pick<RuntimeConfigFieldSpec, 'key' | 'type'>, locale: string): string {
  const leaf = field.key.includes('.') ? field.key.split('.').pop()! : field.key
  const scopedExact = EXACT_FIELD_LABELS[`${namespace}.${leaf}`] ?? EXACT_FIELD_LABELS[leaf]
  if (scopedExact) return pickLocale(scopedExact, locale)

  if (locale === 'en') {
    return humanizeIdentifier(leaf)
  }

  let stripped = leaf
  for (const item of UNIT_SUFFIXES) {
    if (item.suffixRe.test(stripped)) {
      stripped = stripped.replace(item.suffixRe, '')
      break
    }
  }
  stripped = stripped.replace(/(?:TTL|Ttl)$/, 'Expiry')

  const tokens = splitFieldTokens(stripped)
  if (tokens.length === 0) return humanizeIdentifier(leaf)

  const idx = LOCALE_IDX[locale as SupportedLocale] ?? 0
  const sep = locale === 'ko' ? ' ' : ''
  const parts: string[] = []

  for (let i = 0; i < tokens.length; i++) {
    const cur = tokens[i]!
    const next = tokens[i + 1]
    const pair = next ? `${cur}_${next}` : ''
    if (pair && TOKEN_PHRASES[pair]) {
      parts.push(TOKEN_PHRASES[pair]![idx] ?? humanizeIdentifier(pair))
      i += 1
      continue
    }
    const mapped = TOKEN_PHRASES[cur]
    if (mapped) {
      const text = mapped[idx]
      if (text) parts.push(text)
    } else {
      parts.push(humanizeIdentifier(cur))
    }
  }

  const joined = parts.join(sep).replace(/\s+/g, ' ').trim()
  return joined || humanizeIdentifier(leaf)
}
