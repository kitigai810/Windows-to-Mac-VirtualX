import { coreEn, coreJa, coreZh } from './domains/core.gen'
import { vmEn, vmJa, vmZh } from './domains/vm.gen'

export const builtinDict: Record<'ja-JP' | 'zh-CN' | 'en-US', Record<string, string>> = {
	'ja-JP': { ...coreJa, ...vmJa },
	'zh-CN': { ...coreZh, ...vmZh },
  'en-US': { ...coreEn, ...vmEn },
}

export function registerBuiltinDomain(zh: Record<string, string>, en: Record<string, string>, ja: Record<string, string> = {}): void {
	Object.assign(builtinDict['ja-JP'], ja)
  Object.assign(builtinDict['zh-CN'], zh)
  Object.assign(builtinDict['en-US'], en)
}
