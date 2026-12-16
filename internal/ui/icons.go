package ui

import "github.com/egoist/mygo/ui"

// 应用内统一的线性 SVG 图标，适配 macOS 与 Windows
var (
	iconSwitchToOutline = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round"><line x1="2.5" y1="4.8" x2="17.5" y2="4.8"/><line x1="2.5" y1="10" x2="17.5" y2="10"/><line x1="2.5" y1="15.2" x2="17.5" y2="15.2"/></svg>`))

	iconSwitchToFiles = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none"><path d="M5.5 3.2h5.0c1.2 0 2.1.9 2.1 2.1v1.0H7.8c-1.4 0-2.5 1.1-2.5 2.5v4.8h-.6c-1.2 0-2.2-1.0-2.2-2.2V6.2c0-1.7 1.3-3.0 3.0-3.0Z" fill="currentColor"/><path d="M12.6 6.3H7.6c-1.3 0-2.3 1.0-2.3 2.3v5.1c0 1.1.9 2.0 2.0 2.0h.7" stroke="currentColor" stroke-width="1.1" stroke-linecap="round"/><rect x="6.9" y="7.8" width="10.6" height="4.0" rx="2.0" fill="currentColor"/><rect x="6.9" y="13.0" width="10.6" height="4.0" rx="2.0" fill="currentColor"/></svg>`))

	iconSearch = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8.6" cy="8.6" r="5.5"/><line x1="12.7" y1="12.7" x2="17.3" y2="17.3"/></svg>`))

	iconFolder = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor"><path d="M2.2 6.1A2.8 2.8 0 0 1 5 3.3h2.85c.72 0 1.38.37 1.77.98l.56.86c.15.23.4.37.68.37H15a2.8 2.8 0 0 1 2.8 2.8v6.1A2.8 2.8 0 0 1 15 17.2H5a2.8 2.8 0 0 1-2.8-2.8V6.1Z"/></svg>`))

	iconChevronUp    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4.2 10 8 6.2 11.8 10"/></svg>`))
	iconChevronDown  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4.2 6 8 9.8 11.8 6"/></svg>`))
	iconChevronRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M6 4.2 9.8 8 6 11.8"/></svg>`))
	iconFileActions  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><circle cx="8" cy="3.5" r="1.25"/><circle cx="8" cy="8" r="1.25"/><circle cx="8" cy="12.5" r="1.25"/></svg>`))

	iconDoc = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="M6.1 2.7h5l4.8 4.8v7.3a2.5 2.5 0 0 1-2.5 2.5H6.1a2.5 2.5 0 0 1-2.5-2.5V5.2a2.5 2.5 0 0 1 2.5-2.5Z"/><path d="M11 2.8v3.4a1.3 1.3 0 0 0 1.3 1.3h3.4"/><line x1="6.9" y1="10.8" x2="12.9" y2="10.8"/><line x1="6.9" y1="13.8" x2="12.9" y2="13.8"/></svg>`))

	iconClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><line x1="4.5" y1="4.5" x2="11.5" y2="11.5"/><line x1="11.5" y1="4.5" x2="4.5" y2="11.5"/></svg>`))

	iconImmersiveEnter = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 7.5V5.2a1.7 1.7 0 0 1 1.7-1.7h2.3"/><path d="M12.5 3.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3"/><path d="M16.5 12.5v2.3a1.7 1.7 0 0 1-1.7 1.7h-2.3"/><path d="M7.5 16.5H5.2a1.7 1.7 0 0 1-1.7-1.7v-2.3"/></svg>`))
	iconImmersiveExit  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round"><path d="M7.5 3.5v2.3a1.7 1.7 0 0 1-1.7 1.7H3.5"/><path d="M16.5 7.5h-2.3a1.7 1.7 0 0 1-1.7-1.7V3.5"/><path d="M12.5 16.5v-2.3a1.7 1.7 0 0 1 1.7-1.7h2.3"/><path d="M3.5 12.5h2.3a1.7 1.7 0 0 1 1.7 1.7v2.3"/></svg>`))

	iconTypewriterOff = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="4.4" y="2.9" width="11.2" height="14.2" rx="2.1"/><path d="M7.4 6.6h4.2M7.4 10h5.2M7.4 13.4h3.2"/></svg>`))
	iconTypewriterOn  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="4.4" y="2.9" width="11.2" height="14.2" rx="2.1"/><path d="M7.4 7.6h5.2"/><line x1="10" y1="7.6" x2="10" y2="12.8"/></svg>`))
	iconSidebarToggle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3.2" y="3.5" width="13.6" height="13" rx="2.6"/><line x1="7.4" y1="3.5" x2="7.4" y2="16.5"/></svg>`))

	iconBrandHash = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><polygon points="9.2,3.5 12,3.5 8.8,20.5 6,20.5"/><polygon points="15.2,3.5 18,3.5 14.8,20.5 12,20.5"/><polygon points="5.2,7.7 20.4,7.7 19.9,10.4 4.7,10.4"/><polygon points="4.1,13.6 19.3,13.6 18.8,16.3 3.6,16.3"/></svg>`))

	iconCopy  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"><rect x="5.5" y="5.5" width="8" height="8" rx="1.6"/><path d="M10.5 3.6V3.2A1.7 1.7 0 0 0 8.8 1.5H4.2A1.7 1.7 0 0 0 2.5 3.2v4.6a1.7 1.7 0 0 0 1.7 1.7h.4"/></svg>`))
	iconCheck = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 8.5l3 3 6-7"/></svg>`))

	iconImage       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="2.8" y="3.8" width="14.4" height="12.4" rx="2.4"/><circle cx="7.4" cy="8.1" r="1.3"/><path d="M3.4 14.3 7.6 10.6a1.1 1.1 0 0 1 1.5.1l2.2 2.2 1.8-1.6a1.1 1.1 0 0 1 1.5.1l2 2.2"/></svg>`))
	iconImageBroken = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M15.4 16.2H5.2a2.4 2.4 0 0 1-2.4-2.4V6.2c0-.5.2-1 .5-1.4"/><path d="M7.2 3.8h7.6a2.4 2.4 0 0 1 2.4 2.4v7.2"/><line x1="2.8" y1="2.8" x2="17.2" y2="17.2"/><path d="M3.6 13.9 7.2 10.7a1 1 0 0 1 1.4.1l1.7 1.7"/></svg>`))

	// 选区格式工具条图标，形状与 Lucide 一致
	iconFormatBold   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 12h9a4 4 0 0 1 0 8H7a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a4 4 0 0 1 0 8"/></svg>`))
	iconFormatItalic = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="19" x2="10" y1="4" y2="4"/><line x1="14" x2="5" y1="20" y2="20"/><line x1="15" x2="9" y1="4" y2="20"/></svg>`))
	iconFormatCode   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>`))
	iconFormatStrike = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 4H9a3 3 0 0 0-2.83 4"/><path d="M14 12a4 4 0 0 1 0 8H6"/><line x1="4" x2="20" y1="12" y2="12"/></svg>`))

	// 设置页图标
	iconSliders  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="3.5" y1="6" x2="16.5" y2="6"/><circle cx="7.5" cy="6" r="1.8" fill="currentColor" stroke="none"/><line x1="3.5" y1="14" x2="16.5" y2="14"/><circle cx="12.5" cy="14" r="1.8" fill="currentColor" stroke="none"/></svg>`))
	iconKeyboard = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="2.6" y="4.8" width="14.8" height="10.4" rx="2.4"/><line x1="5.8" y1="8.3" x2="6.2" y2="8.3"/><line x1="9.8" y1="8.3" x2="10.2" y2="8.3"/><line x1="13.8" y1="8.3" x2="14.2" y2="8.3"/><line x1="6.8" y1="11.8" x2="13.2" y2="11.8"/></svg>`))
	iconInfo     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="10" cy="10" r="7.2"/><line x1="10" y1="9.4" x2="10" y2="13.6"/><circle cx="10" cy="6.6" r="0.6" fill="currentColor" stroke="none"/></svg>`))
	iconReset    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><path d="M3.2 6.8a5 5 0 1 1 1.1 5.1"/><polyline points="3 3.6 3.2 6.8 6.4 6.6"/></svg>`))
)
