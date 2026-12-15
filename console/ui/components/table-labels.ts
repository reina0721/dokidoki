import { computed } from 'vue'
import { useLocale } from '../overlays-adapter/index.ts'

const copy = {
  'en': { empty: 'No records found', error: 'Could not load records', errorHint: 'Check the connection and try again.', retry: 'Retry', total: 'Total', rows: 'Rows', perPage: 'Rows per page', previous: 'Previous page', next: 'Next page', selectAll: 'Select all rows on this page', selectRow: 'Select row', offsetHint: 'Refine the filters to see more records.' },
  'zh-Hans': { empty: '暂无匹配记录', error: '记录加载失败', errorHint: '检查连接后重试。', retry: '重试', total: '总计', rows: '记录', perPage: '每页行数', previous: '上一页', next: '下一页', selectAll: '选择本页全部记录', selectRow: '选择记录', offsetHint: '请缩小筛选范围以查看更多记录。' },
  'zh-Hant': { empty: '暫無符合記錄', error: '記錄載入失敗', errorHint: '請檢查連線後重試。', retry: '重試', total: '總計', rows: '記錄', perPage: '每頁列數', previous: '上一頁', next: '下一頁', selectAll: '選取本頁全部記錄', selectRow: '選取記錄', offsetHint: '請縮小篩選範圍以查看更多記錄。' },
  'ja': { empty: '該当するレコードがありません', error: 'レコードを読み込めませんでした', errorHint: '接続を確認してもう一度お試しください。', retry: '再試行', total: '合計', rows: '件数', perPage: 'ページあたりの件数', previous: '前のページ', next: '次のページ', selectAll: 'このページの全行を選択', selectRow: '行を選択', offsetHint: '絞り込み条件を追加してください。' },
  'ko': { empty: '일치하는 기록이 없습니다', error: '목록을 불러올 수 없습니다', errorHint: '연결을 확인하고 다시 시도하세요.', retry: '다시 시도', total: '합계', rows: '행', perPage: '페이지당 행 수', previous: '이전 페이지', next: '다음 페이지', selectAll: '이 페이지의 모든 행 선택', selectRow: '행 선택', offsetHint: '필터를 좁혀 더 많은 기록을 확인하세요.' },
}

export function useTableLabels() {
  const locale = useLocale()
  return computed(() => copy[locale.value as keyof typeof copy] ?? copy.en)
}
