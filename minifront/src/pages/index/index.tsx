// minifront/src/pages/index/index.tsx
import SDUIPageContainer from '../../components/SDUI/SDUIPageContainer'

/**
 * 小程序首页入口：复用统一 SDUI 容器，仅固定 page_id=home 与首页分享兜底。
 */
export default function Index() {
  return (
    <SDUIPageContainer
      pageId='home'
      defaultTitle=''
      shareBasePath='/pages/index/index'
      defaultTimelineQuery='from=timeline'
    />
  )
}
