import type { SupportedLocale } from '@dokidoki/contracts'
import { computed } from 'vue'
import { useLocale } from 'reka-ui'

const controlLabels = {
  en: { clear: 'Clear', close: 'Close', sections: 'Sections', apply: 'Apply', rangeError: 'Check the dates and their order.', rangePartial: 'Choose the other date to complete the range.', notifications: 'Notifications' },
  'zh-Hans': { clear: '清空', close: '关闭', sections: '分区', apply: '应用', rangeError: '请检查日期和起止顺序。', rangePartial: '请选择另一日期以补全范围。', notifications: '通知' },
  'zh-Hant': { clear: '清空', close: '關閉', sections: '分區', apply: '套用', rangeError: '請檢查日期與起訖順序。', rangePartial: '請選擇另一日期以完成範圍。', notifications: '通知' },
  ja: { clear: 'クリア', close: '閉じる', sections: 'セクション', apply: '適用', rangeError: '日付と順序を確認してください。', rangePartial: 'もう一方の日付を選択してください。', notifications: '通知' },
  ko: { clear: '지우기', close: '닫기', sections: '섹션', apply: '적용', rangeError: '날짜와 순서를 확인하세요.', rangePartial: '기간을 완성하려면 다른 날짜를 선택하세요.', notifications: '알림' },
} satisfies Record<SupportedLocale, { clear: string; close: string; sections: string; apply: string; rangeError: string; rangePartial: string; notifications: string }>

export function useControlLabels() {
  const locale = useLocale()
  return computed(() => controlLabels[locale.value as SupportedLocale] ?? controlLabels.en)
}
