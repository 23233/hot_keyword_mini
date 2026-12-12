// minifront/src/pages/sdui_lab/index.tsx
import type { BlockItem, PageResponseEnvelope } from '../../types/sdui'
import SDUIPageContainer from '../../components/SDUI/SDUIPageContainer'

/**
 * SDUI 2.0 新原语本地验收页。
 * 页面协议完全静态注入，不依赖后端与数据库；仅当构建时声明
 * TARO_APP_SDUI_LAB=true 才会被打进小程序产物，正式提审包默认不包含此页。
 */

/** 表单校验规则：与 form 原语共享同一套协议字段 */
const labFormRules = [
  { key: 'name', label: '昵称', required: true, min_length: 2 },
  { key: 'phone', label: '手机号', pattern: '^1[3-9]\\d{9}$', message: '手机号格式不正确' }
]

/** 瀑布流条目：cover_height 决定贪心装列时使用的高度 */
const labFeedItems = [
  { id: 'f1', title: '热歌榜 · 周更', cover_height: 160 },
  { id: 'f2', title: '新歌速递', cover_height: 220 },
  { id: 'f3', title: '歌手指数', cover_height: 120 },
  { id: 'f4', title: '飙升榜', cover_height: 200 }
]

/** 吸顶分组数据：每组自带组头与条目 */
const labGroups = [
  {
    id: 'g1',
    title: '本周热榜',
    items: [
      { id: 'r1', name: '歌手 A · 1.2 亿播放' },
      { id: 'r2', name: '歌手 B · 9860 万播放' }
    ]
  },
  {
    id: 'g2',
    title: '潜力新声',
    items: [
      { id: 'r3', name: '歌手 C · 4200 万播放' },
      { id: 'r4', name: '歌手 D · 3120 万播放' }
    ]
  }
]

/** 拖拽排序初始状态：状态来源唯一为 $state.playlist */
const labInitialState = {
  playlist: [
    { id: 'p1', name: '歌曲一' },
    { id: 'p2', name: '歌曲二' },
    { id: 'p3', name: '歌曲三' }
  ],
  gesture: ''
}

/** 构造一块标准卡片容器，统一验收页的视觉基线 */
function card(id: string, title: string, children: BlockItem[]): BlockItem {
  return {
    id,
    type: 'view',
    tw: 'flex flex-col gap-[16rpx] p-[24rpx] bg-[#ffffff] rounded-[24rpx]',
    children: [
      { id: `${id}_title`, type: 'text', props: { text: title }, tw: 'text-[30rpx] font-semibold text-[#1d1d1f]' },
      ...children
    ]
  }
}

/** 静态验收协议：覆盖 markdown / form / field / masonry / sticky_group / date_range / sortable / progress */
const labEnvelope: PageResponseEnvelope = {
  protocol_version: '2.0',
  schema_version: 3,
  request_id: 'sdui-lab-local',
  page: {
    page_id: 'sdui_lab',
    revision: 1,
    status: 'published',
    hidden: true,
    title: 'SDUI 原语验收',
    business_type: 'sdui_lab',
    intent: 'query',
    theme: 'light_clean',
    accent_color: '#0071e3',
    require_auth: false,
    blocks: [
      {
        id: 'lab_root',
        type: 'view',
        tw: 'flex flex-col gap-[24rpx] p-[24rpx] bg-[#f5f5f7]',
        children: [
          card('lab_markdown_card', 'Markdown 富文本', [
            {
              id: 'lab_markdown',
              type: 'markdown',
              props: {
                content: '## 协议驱动内容\n\n- 支持**加粗**、*斜体*与`行内代码`\n- 支持[链接](https://developers.weixin.qq.com/)与图片\n\n> 引用：所有排版由服务端下发。\n\n```js\nconst sdui = "2.0"\n```',
                allow_images: true,
                allow_links: true,
                user_select: true
              },
              tw: 'text-[26rpx] text-[#1d1d1f] leading-[1.6]'
            }
          ]),
          card('lab_gesture_card', '手势事件', [
            {
              id: 'lab_gesture',
              type: 'view',
              tw: 'flex items-center justify-center h-[160rpx] bg-[#eef1f6] rounded-[16rpx]',
              // 验收页单独放宽判定窗口：IDE 自动化触控分多次下发，默认 600ms / 300ms 窗口无法跨调用命中；
              // 阈值边界本身由 tests/gesture.test.ts 覆盖，这里只验证「触摸 → 判定 → 动作 → 状态 → 渲染」整链。
              props: { gesture: { swipe: { vertical: true, max_duration: 20000 }, double_tap: { interval_ms: 20000 } } },
              events: {
                swipe_left: [{ type: 'set_state', payload: { key: 'gesture', value: '左滑命中' } }],
                swipe_right: [{ type: 'set_state', payload: { key: 'gesture', value: '右滑命中' } }],
                double_tap: [{ type: 'set_state', payload: { key: 'gesture', value: '双击命中' } }]
              },
              children: [
                { id: 'lab_gesture_text', type: 'text', props: { text: '{{$state.gesture || "在此滑动或双击"}}' }, tw: 'text-[26rpx] text-[#0071e3]' }
              ]
            }
          ]),
          card('lab_progress_card', '进度条', [
            {
              id: 'lab_progress',
              type: 'progress',
              props: { percent: 62, show_info: true, active_color: '#0071e3', stroke_width: 8 }
            }
          ]),
          card('lab_date_card', '日期区间', [
            {
              id: 'lab_date_range',
              type: 'date_range',
              props: {
                start_key: 'filters.start_date',
                end_key: 'filters.end_date',
                start: '2026-12-01',
                end: '2026-12-10',
                separator: '至',
                change_action: { type: 'toast', payload: { title: '日期区间已更新' } }
              }
            }
          ]),
          card('lab_masonry_card', '瀑布流 / 不等高双列', [
            {
              id: 'lab_masonry',
              type: 'masonry',
              props: {
                items: '$data.feed',
                columns: 2,
                gap: '12rpx',
                height_field: 'cover_height',
                item_height: '160rpx'
              },
              template: {
                id: 'lab_masonry_item',
                type: 'view',
                tw: 'flex flex-col gap-[8rpx] p-[16rpx] bg-[#f5f5f7] rounded-[16rpx]',
                children: [
                  { id: 'lab_masonry_box', type: 'view', props: { height: 96 }, tw: 'w-full h-[96rpx] bg-[#dfe7f5] rounded-[12rpx]' },
                  { id: 'lab_masonry_text', type: 'text', props: { text: '{{$item.title}}' }, tw: 'text-[24rpx] text-[#1d1d1f]' }
                ]
              }
            }
          ]),
          card('lab_sticky_card', '分组吸顶', [
            {
              id: 'lab_sticky_group',
              type: 'sticky_group',
              props: { groups: '$data.groups', items_field: 'items', sticky: true, sticky_top: '0', item_gap: '8rpx' },
              slots: {
                header: [
                  {
                    id: 'lab_sticky_header',
                    type: 'view',
                    tw: 'px-[16rpx] py-[12rpx] bg-[#eef1f6] rounded-[12rpx]',
                    children: [{ id: 'lab_sticky_header_text', type: 'text', props: { text: '{{$group.title}}' }, tw: 'text-[24rpx] font-semibold text-[#0071e3]' }]
                  }
                ],
                item: [
                  {
                    id: 'lab_sticky_item',
                    type: 'view',
                    tw: 'px-[16rpx] py-[10rpx] bg-[#ffffff]',
                    children: [{ id: 'lab_sticky_item_text', type: 'text', props: { text: '{{$item.name}}' }, tw: 'text-[24rpx] text-[#1d1d1f]' }]
                  }
                ]
              }
            }
          ]),
          card('lab_sortable_card', '拖拽排序（长按拖动）', [
            {
              id: 'lab_sortable',
              type: 'sortable',
              props: {
                items: '$state.playlist',
                state_key: 'playlist',
                auto_reorder: true,
                item_height: '88rpx',
                item_gap: '8rpx',
                long_press_ms: 240
              },
              template: {
                id: 'lab_sortable_item',
                type: 'view',
                tw: 'flex flex-row items-center justify-between px-[20rpx] py-[20rpx] bg-[#ffffff] rounded-[16rpx] border',
                children: [
                  { id: 'lab_sortable_text', type: 'text', props: { text: '{{$item.name}}' }, tw: 'text-[26rpx] text-[#1d1d1f]' },
                  { id: 'lab_sortable_icon', type: 'icon', props: { name: 'menu', size: 18 }, tw: 'text-[#8e8e93]' }
                ]
              }
            }
          ]),
          card('lab_form_card', '表单与校验', [
            {
              id: 'lab_form',
              type: 'form',
              props: {
                state_key: 'form',
                rules: labFormRules,
                validate_on: 'blur',
                disabled: false
              },
              children: [
                {
                  id: 'lab_field_name',
                  type: 'field',
                  props: { label: '昵称', required: true, error_key: 'form.name', hint: '至少 2 个字符' },
                  children: [
                    { id: 'lab_input_name', type: 'input', props: { state_key: 'form.name', placeholder: '请输入昵称', maxlength: 20 }, tw: 'w-full px-[16rpx] py-[16rpx] bg-[#f5f5f7] rounded-[12rpx] text-[26rpx]' }
                  ]
                },
                {
                  id: 'lab_field_phone',
                  type: 'field',
                  props: { label: '手机号', required: true, error_key: 'form.phone' },
                  children: [
                    { id: 'lab_input_phone', type: 'input', props: { state_key: 'form.phone', input_type: 'number', placeholder: '请输入手机号', maxlength: 11 }, tw: 'w-full px-[16rpx] py-[16rpx] bg-[#f5f5f7] rounded-[12rpx] text-[26rpx]' }
                  ]
                }
              ],
              slots: {
                footer: [
                  {
                    id: 'lab_form_submit',
                    type: 'button',
                    props: { text: '提交表单' },
                    tw: 'w-full py-[20rpx] bg-[#0071e3] text-[#ffffff] text-[26rpx] font-semibold rounded-[16rpx] text-center',
                    action: {
                      type: 'form_submit',
                      payload: {
                        state_key: 'form',
                        rules: labFormRules,
                        on_valid: [{ type: 'toast', payload: { title: '表单校验通过' } }],
                        on_invalid: [{ type: 'toast', payload: { title: '请检查表单填写' } }]
                      }
                    }
                  }
                ]
              }
            }
          ]),
        ]
      }
    ]
  },
  data: {
    feed: labFeedItems,
    groups: labGroups
  },
  capabilities_required: [],
  cache: { etag: 'lab-local', max_age: 0 },
  fallback: { page_id: 'home', mode: 'none' }
}

/** 本地验收页入口：沿用线上页面容器，交互、状态与动作全部走真实运行时 */
export default function SDUILabPage() {
  return <SDUIPageContainer pageId="sdui_lab" defaultTitle="SDUI 原语验收" staticEnvelope={labEnvelope} staticState={labInitialState} />
}
