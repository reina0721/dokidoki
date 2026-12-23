import {
  DARK_CANVAS_HEX,
  DEFAULT_PALETTE_ID,
  DEFAULT_SEED_HEX,
  LIGHT_CANVAS_HEX,
  PRESET_THEME_PALETTES,
  normalizeHexColor,
} from './palette.ts'

export const THEME_PREF_STORAGE_KEY = 'prefs:visual:v2'
export const THEME_PREF_WEB_STORAGE_FULL_KEY = 'dokidoki:web:prefs:visual:v2'

export type WallpaperPresetId = 'none' | 'sakura-breeze' | 'starlight-harbor' | 'atelier-sky' | 'custom'

export interface VisualPreferencesSnapshot {
  readonly themeType: 'system' | 'light' | 'dark'
  readonly paletteId: string
  readonly customSeedHex: string
  readonly acrylicEnabled: boolean
  readonly coloredDock: boolean
  readonly reducedMotion: boolean
  /**
   * Optional opt-in canvas wallpaper preset (`'none'` keeps 100% pure `#ffffff` / `#141416` default canvas).
   */
  readonly wallpaperId?: WallpaperPresetId
}

export const DEFAULT_VISUAL_PREFERENCES: VisualPreferencesSnapshot = {
  themeType: 'system',
  paletteId: DEFAULT_PALETTE_ID,
  customSeedHex: DEFAULT_SEED_HEX,
  acrylicEnabled: true,
  coloredDock: false,
  reducedMotion: false,
  wallpaperId: 'none',
}

export function resolveEffectiveSeedHex(prefs: Pick<VisualPreferencesSnapshot, 'paletteId' | 'customSeedHex'>): string {
  if (prefs.paletteId === 'custom') {
    return normalizeHexColor(prefs.customSeedHex, DEFAULT_SEED_HEX)
  }
  const found = PRESET_THEME_PALETTES.find(p => p.id === prefs.paletteId)
  return found ? found.hex : DEFAULT_SEED_HEX
}

/**
 * Synchronous zero-FOUC inline `<head>` script locking theme attributes before first paint.
 */
export function getThemeBootInlineScript(): string {
  const presetMap = Object.fromEntries(PRESET_THEME_PALETTES.map(p => [p.id, p.hex]))
  return `(function(){try{var d=document.documentElement;var m=${JSON.stringify(presetMap)};var raw=localStorage.getItem(${JSON.stringify(THEME_PREF_WEB_STORAGE_FULL_KEY)});var p=raw?JSON.parse(raw):null;var t=p&&p.themeType?p.themeType:'system';var dark=t==='dark'||(t==='system'&&window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches);d.dataset.theme=dark?'dark':'light';var tc=dark?${JSON.stringify(DARK_CANVAS_HEX)}:${JSON.stringify(LIGHT_CANVAS_HEX)};var meta=document.querySelector('meta[name="theme-color"]');if(!meta&&document.head){meta=document.createElement('meta');meta.name='theme-color';document.head.appendChild(meta);}if(meta){meta.setAttribute('content',tc);}var pid=p&&p.paletteId?p.paletteId:${JSON.stringify(DEFAULT_PALETTE_ID)};var hex=pid==='custom'&&p&&typeof p.customSeedHex==='string'&&/^#[0-9a-f]{6}$/i.test(p.customSeedHex)?p.customSeedHex.toLowerCase():(m[pid]||${JSON.stringify(DEFAULT_SEED_HEX)});d.dataset.seed=hex;d.style.setProperty('--dkf-accent',hex);d.dataset.acrylic=(p&&p.acrylicEnabled===false)?'off':'on';d.dataset.coloredDock=(p&&p.coloredDock===true)?'true':'false';var wp=(p&&typeof p.wallpaperId==='string')?p.wallpaperId:'none';if(wp&&wp!=='none'){d.dataset.wallpaper=wp;}var rm=(p&&p.reducedMotion===true)||(window.matchMedia&&window.matchMedia('(prefers-reduced-motion: reduce)').matches);d.dataset.reducedMotion=rm?'true':'false';d.dataset.booting='true';requestAnimationFrame(function(){d.removeAttribute('data-booting');});}catch(e){}})();`
}
