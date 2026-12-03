// minifront/config/plugins/weapp-wxml-sanitize.cjs
/**
 * 微信小程序编译产物 WXML 兼容修正插件：
 * 1) Taro 4.2.1 在启用 enablePageMeta 时会为页面注入无条件 <navigation-bar>，
 *    但未给 background-color 设置默认值，真机首帧挂载即报错：
 *    `[Component] <navigation-bar>: setNavigationBarColor:fail:invalid color`。
 *    这里为 <navigation-bar> 补充条件门控与合法 6 位默认色值，仅当页面真正传入时渲染。
 * 2) Taro 4.2.1 在 base.wxml 的 <scroll-view> 上默认注入 Skyline 专属 padding 属性，
 *    在 WebView 渲染模式下会触发大量 warning，这里安全移除该无效属性。
 */
module.exports = (ctx) => {
  ctx.modifyBuildAssets(({ assets }) => {
    for (const [assetPath, asset] of Object.entries(assets)) {
      if (!assetPath.endsWith('.wxml') || !asset || typeof asset.source !== 'function') {
        continue
      }
      const raw = asset.source()
      const text = Buffer.isBuffer(raw) ? raw.toString('utf8') : String(raw)
      let next = text

      // 1. 修正 page-meta 内 <navigation-bar> 缺失默认背景色导致的真机报错
      if (next.includes('<navigation-bar ') && next.includes('background-color="{{navigationBar.p0}}"')) {
        next = next.replace(
          /<navigation-bar\s+/g,
          '<navigation-bar wx:if="{{navigationBar && navigationBar.p0}}" '
        )
        next = next.replace(
          /background-color="\{\{navigationBar\.p0\}\}"/g,
          `background-color="{{navigationBar.p0||'#ffffff'}}"`
        )
      }

      // 2. 移除 WebView 渲染模式下不支持的 <scroll-view padding="..."> 属性消除控制台警告
      if (assetPath.endsWith('base.wxml') && next.includes(' padding="{{i.p12||[0,0,0,0]}}"')) {
        next = next.replace(/ padding="\{\{i\.p12\|\|\[0,0,0,0\]\}\}"/g, '')
      }

      if (next !== text) {
        const buf = Buffer.from(next, 'utf8')
        assets[assetPath] = {
          source: () => buf,
          size: () => buf.length
        }
      }
    }
  })
}
