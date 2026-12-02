// minifront/src/utils/audioPlayer.ts
/**
 * SDUI v2 全局音频播放单例 (AudioPlayerManager)
 * 优先使用微信原生 BackgroundAudioManager，不可用时回退 InnerAudioContext 或纯状态兜底（测试/H5 环境）。
 * 所有播放态变化实时同步至 appStore.player，供 audio_player_stage 与 mini_player_bar 等积木响应式消费。
 */
import Taro from '@tarojs/taro'
import { appStore } from './appStore'
import { resolveRemoteUrl } from '../config/env'

/** 单条解析后的 LRC 歌词行 */
export interface LyricLine {
  // 起始时间（秒）
  time: number
  // 歌词正文
  text: string
}

/** 音频作品数据结构 */
export interface AudioWork {
  id: string
  title: string
  artist?: string
  cover_color?: string
  cover_url?: string
  audio_url: string
  duration?: number
  lyrics?: string
  lyric_lines?: LyricLine[]
  extra?: Record<string, any>
}

/** 同步到 $app.player 的完整状态结构 */
export interface AudioPlayerState {
  currentWork: AudioWork | null
  queue: AudioWork[]
  currentIndex: number
  isPlaying: boolean
  currentTime: number
  duration: number
  progressPercent: number
  activeLyricIndex: number
}

/**
 * 解析标准 LRC 歌词文本，支持单行多时间戳（如 [00:12.34][01:02.00]歌词）与毫秒精度
 */
export function parseLRC(lrcText?: string): LyricLine[] {
  if (!lrcText || typeof lrcText !== 'string') return []
  const lines: LyricLine[] = []
  const timeTagReg = /\[(\d{1,3}):(\d{1,2})(?:\.(\d{1,3}))?\]/g

  for (const rawLine of lrcText.split(/\r?\n/)) {
    const trimmed = rawLine.trim()
    if (!trimmed) continue

    const timestamps: number[] = []
    let match: RegExpExecArray | null
    timeTagReg.lastIndex = 0
    while ((match = timeTagReg.exec(trimmed)) !== null) {
      const minutes = Number(match[1])
      const seconds = Number(match[2])
      const fracStr = match[3] || '0'
      const frac = fracStr.length === 3 ? Number(fracStr) / 1000 : Number(fracStr) / Math.pow(10, fracStr.length)
      if (Number.isFinite(minutes) && Number.isFinite(seconds) && Number.isFinite(frac)) {
        timestamps.push(minutes * 60 + seconds + frac)
      }
    }

    if (timestamps.length === 0) continue
    const text = trimmed.replace(timeTagReg, '').trim()
    for (const time of timestamps) {
      lines.push({ time, text })
    }
  }

  lines.sort((a, b) => a.time - b.time)
  return lines
}

/**
 * 根据当前播放秒数定位激活歌词索引（无匹配返回 -1）
 */
export function findActiveLyricIndex(lines: LyricLine[], currentTime: number): number {
  if (!Array.isArray(lines) || lines.length === 0) return -1
  const t = Number.isFinite(currentTime) ? currentTime : 0
  let active = -1
  for (let i = 0; i < lines.length; i++) {
    if (lines[i].time <= t + 0.05) {
      active = i
    } else {
      break
    }
  }
  return active
}

/** 归一化音频作品对象（兼容原版 gtt_bk 与 SDUI 多种字段命名，无音频流地址时也允许更新 UI 播放态） */
function normalizeWork(raw: any): AudioWork | null {
  if (!raw || typeof raw !== 'object') return null
  const rawAudioUrl = String(
    raw.audio_url || raw.play_url || raw.preview_url || raw.mp3_url || raw.src || raw.url || ''
  ).trim()
  const audioUrl = rawAudioUrl ? resolveRemoteUrl(rawAudioUrl) : ''
  const rawId = String(raw.id || raw.track_id || raw.work_id || raw.song_id || raw._id || '').trim()
  const rawTitle = String(raw.title || raw.name || raw.song_name || '').trim()
  if (!audioUrl && !rawId && !rawTitle) return null

  const artistFromList = Array.isArray(raw.artist_names)
    ? raw.artist_names
      .map((a: any) => (a && typeof a === 'object' ? String(a.name || '').trim() : String(a || '').trim()))
      .filter(Boolean)
      .join(' / ')
    : ''
  const artist = String(
    raw.artist || raw.singer || raw.creator?.name || artistFromList || ''
  ).trim()
  const rawCoverUrl = String(raw.cover_url || raw.cover || raw.pic_url || raw.album_pic || '').trim()
  const coverUrl = rawCoverUrl ? resolveRemoteUrl(rawCoverUrl) : ''
  const coverColor = String(raw.cover_color || '').trim()
  const lyrics = typeof raw.lyrics === 'string' ? raw.lyrics : (typeof raw.lrc === 'string' ? raw.lrc : undefined)
  const lyricLines = Array.isArray(raw.lyric_lines) ? raw.lyric_lines : parseLRC(lyrics)
  return {
    id: rawId || audioUrl || rawTitle,
    title: rawTitle || '未命名音频',
    artist,
    cover_color: coverColor || undefined,
    cover_url: coverUrl,
    audio_url: audioUrl,
    duration: Number.isFinite(Number(raw.duration)) ? Number(raw.duration) : 0,
    lyrics,
    lyric_lines: lyricLines,
    extra: raw.extra && typeof raw.extra === 'object' ? raw.extra : undefined
  }
}

class AudioPlayerManager {
  private bgManager: any = null
  private innerAudio: any = null
  private initialized = false
  // 全局唯一 BackgroundAudioManager 监听器只绑定一次，避免 destroy 后重绑导致回调叠加
  private bgEventsBound = false
  // 切歌到无音频流曲目时主动 stop 旧音轨的抑制标志，避免 onStop 反杀新曲目 UI 播放态
  private suppressStopUntil = 0
  // onTimeUpdate 节流时间戳与上次同步的整数秒
  private lastTimeUpdateAt = 0
  private lastTimeUpdateSec = -1

  private state: AudioPlayerState = {
    currentWork: null,
    queue: [],
    currentIndex: -1,
    isPlaying: false,
    currentTime: 0,
    duration: 0,
    progressPercent: 0,
    activeLyricIndex: -1
  }

  constructor() {
    this.syncToStore()
  }

  /** 延迟初始化原生音频引擎，避免在非微信或测试环境下构造时崩溃 */
  private ensureEngine(): void {
    if (this.initialized) return
    this.initialized = true

    try {
      if (typeof Taro.getBackgroundAudioManager === 'function') {
        const bg = Taro.getBackgroundAudioManager()
        if (bg) {
          this.bgManager = bg
          if (!this.bgEventsBound) {
            this.bindEngineEvents(bg, true)
            this.bgEventsBound = true
          }
          return
        }
      }
    } catch {
      // 非微信小程序或不支持后台音频时回退 InnerAudioContext
    }

    try {
      if (typeof Taro.createInnerAudioContext === 'function') {
        const inner = Taro.createInnerAudioContext()
        if (inner) {
          this.innerAudio = inner
          this.bindEngineEvents(inner, false)
        }
      }
    } catch {
      // 测试环境无音频引擎，保留纯状态管理兜底
    }
  }

  private bindEngineEvents(engine: any, isBackground: boolean): void {
    engine.onPlay?.(() => {
      this.patchState({ isPlaying: true })
    })
    engine.onPause?.(() => {
      this.patchState({ isPlaying: false })
    })
    engine.onStop?.(() => {
      if (Date.now() < this.suppressStopUntil) {
        this.suppressStopUntil = 0
        return
      }
      this.patchState({ isPlaying: false, currentTime: 0, progressPercent: 0, activeLyricIndex: -1 })
    })
    engine.onEnded?.(() => {
      if (this.state.currentIndex >= 0 && this.state.currentIndex + 1 < this.state.queue.length) {
        this.next()
      } else {
        this.patchState({ isPlaying: false, progressPercent: 100 })
      }
    })
    engine.onTimeUpdate?.(() => {
      const currentTime = Number(engine.currentTime || 0)
      const duration = Number(engine.duration || this.state.duration || 0)
      const now = Date.now()
      const currentSec = Math.floor(Number.isFinite(currentTime) ? currentTime : 0)
      // 节流：500ms 内且秒数未变化时跳过，避免高频触发全队列深拷贝
      if (now - this.lastTimeUpdateAt < 500 && currentSec === this.lastTimeUpdateSec) {
        return
      }
      this.lastTimeUpdateAt = now
      this.lastTimeUpdateSec = currentSec
      this.updateProgress(currentTime, duration)
    })
    engine.onError?.((err: any) => {
      // 模拟器或无解码器环境可能立即触发音频错误，仅记录告警，不破坏已同步的 UI 播放态
      console.warn('[AudioPlayer] 音频播放异常（已降级保持 UI 状态）:', err)
    })
    if (isBackground) {
      engine.onNext?.(() => this.next())
      engine.onPrev?.(() => this.prev())
    }
  }

  /** 同步进度与当前激活歌词行 */
  private updateProgress(currentTime: number, duration?: number): void {
    const safeCurrent = Number.isFinite(currentTime) && currentTime >= 0 ? currentTime : 0
    const safeDuration = Number.isFinite(duration) && (duration as number) > 0
      ? (duration as number)
      : (this.state.duration || this.state.currentWork?.duration || 0)
    const progressPercent = safeDuration > 0
      ? Math.min(100, Math.max(0, Math.round((safeCurrent / safeDuration) * 10000) / 100))
      : 0
    const lines = this.state.currentWork?.lyric_lines || []
    const activeLyricIndex = findActiveLyricIndex(lines, safeCurrent)

    this.patchState({
      currentTime: safeCurrent,
      duration: safeDuration,
      progressPercent,
      activeLyricIndex
    })
  }

  private patchState(patch: Partial<AudioPlayerState>): void {
    this.state = { ...this.state, ...patch }
    // 增量 patch 至 appStore.player，避免高频 onTimeUpdate 触发全队列与 currentWork 深拷贝
    appStore.patch('player', patch as Record<string, any>)
  }

  private syncToStore(): void {
    appStore.set('player', this.state)
  }

  /** 获取当前播放器状态快照 */
  getState(): AudioPlayerState {
    return this.state
  }

  /** 播放指定作品（可选传入播放队列） */
  play(rawWork: any, rawQueue?: any[]): AudioPlayerState {
    this.ensureEngine()
    const work = normalizeWork(rawWork)
    if (!work) return this.state

    let nextQueue = this.state.queue
    if (Array.isArray(rawQueue) && rawQueue.length > 0) {
      nextQueue = rawQueue.map(normalizeWork).filter(Boolean) as AudioWork[]
    }

    let idx = nextQueue.findIndex((item) => item.id === work.id)
    if (idx === -1) {
      nextQueue = [...nextQueue, work]
      idx = nextQueue.length - 1
    } else {
      // 命中队列既有曲目时替换为最新 work，确保换链后的新 audio_url/歌词/封面生效
      nextQueue = nextQueue.map((item, i) => (i === idx ? work : item))
    }

    // 切歌时重置进度更新节流状态，确保新曲目首帧进度立即刷新
    this.lastTimeUpdateAt = 0
    this.lastTimeUpdateSec = -1

    this.patchState({
      currentWork: work,
      queue: nextQueue,
      currentIndex: idx,
      isPlaying: true,
      currentTime: 0,
      duration: work.duration || 0,
      progressPercent: 0,
      activeLyricIndex: findActiveLyricIndex(work.lyric_lines || [], 0)
    })

    if (work.audio_url) {
      // 切歌重设 src 前开启短窗口抑制旧音轨异步 onStop，避免反杀新曲目播放态
      this.suppressStopUntil = Date.now() + 500
      try {
        if (this.bgManager) {
          this.bgManager.title = work.title
          this.bgManager.singer = work.artist || ''
          this.bgManager.coverImgUrl = work.cover_url || ''
          this.bgManager.src = work.audio_url
          this.bgManager.play?.()
        } else if (this.innerAudio) {
          this.innerAudio.src = work.audio_url
          this.innerAudio.play?.()
        }
      } catch (err) {
        console.warn('[AudioPlayer] 原生音频驱动异常，已降级保持 UI 状态:', err)
      }
    } else {
      // 无可用音频流地址时先停止旧音轨，避免上一首音频继续串音；使用 500ms 时间窗抑制原生异步 onStop 反杀当前 UI 状态
      this.suppressStopUntil = Date.now() + 500
      try {
        if (this.bgManager) {
          this.bgManager.stop?.() ?? this.bgManager.pause?.()
        } else if (this.innerAudio) {
          this.innerAudio.stop?.() ?? this.innerAudio.pause?.()
        }
      } catch (err) {
        console.warn('[AudioPlayer] 停止旧音轨异常:', err)
      }
    }

    return this.state
  }

  /** 暂停播放 */
  pause(): AudioPlayerState {
    this.ensureEngine()
    try {
      if (this.bgManager) {
        this.bgManager.pause?.()
      } else if (this.innerAudio) {
        this.innerAudio.pause?.()
      }
    } catch (err) {
      console.warn('[AudioPlayer] 暂停音频异常:', err)
    }
    this.patchState({ isPlaying: false })
    return this.state
  }

  /** 恢复播放 */
  resume(): AudioPlayerState {
    this.ensureEngine()
    if (!this.state.currentWork) return this.state
    if (this.state.currentWork.audio_url) {
      try {
        if (this.bgManager) {
          this.bgManager.play?.()
        } else if (this.innerAudio) {
          this.innerAudio.play?.()
        }
      } catch (err) {
        console.warn('[AudioPlayer] 恢复播放异常:', err)
      }
    }
    this.patchState({ isPlaying: true })
    return this.state
  }

  /** 切换播放/暂停 */
  toggle(): AudioPlayerState {
    return this.state.isPlaying ? this.pause() : this.resume()
  }

  /** 停止播放并归零进度 */
  stop(): AudioPlayerState {
    this.ensureEngine()
    try {
      if (this.bgManager) {
        this.bgManager.stop?.()
      } else if (this.innerAudio) {
        this.innerAudio.stop?.()
      }
    } catch (err) {
      console.warn('[AudioPlayer] 停止播放异常:', err)
    }
    this.patchState({
      isPlaying: false,
      currentTime: 0,
      progressPercent: 0,
      activeLyricIndex: -1
    })
    return this.state
  }

  /** 跳转到指定秒数 */
  seek(seconds: number): AudioPlayerState {
    this.ensureEngine()
    const target = Number.isFinite(seconds) ? Math.max(0, seconds) : 0
    // 跳转进度后重置节流时间戳，确保下一次 onTimeUpdate 立即同步
    this.lastTimeUpdateAt = 0
    this.lastTimeUpdateSec = -1
    try {
      if (this.bgManager) {
        this.bgManager.seek?.(target)
      } else if (this.innerAudio) {
        this.innerAudio.seek?.(target)
      }
    } catch (err) {
      console.warn('[AudioPlayer] 跳转进度异常:', err)
    }
    this.updateProgress(target)
    return this.state
  }

  /** 播放队列下一首 */
  next(): AudioPlayerState {
    if (this.state.queue.length === 0) return this.state
    const nextIdx = (this.state.currentIndex + 1) % this.state.queue.length
    return this.play(this.state.queue[nextIdx], this.state.queue)
  }

  /** 播放队列上一首 */
  prev(): AudioPlayerState {
    if (this.state.queue.length === 0) return this.state
    const prevIdx = (this.state.currentIndex - 1 + this.state.queue.length) % this.state.queue.length
    return this.play(this.state.queue[prevIdx], this.state.queue)
  }

  /** 将单个或多个作品加入播放队列（去重，可选立即播放） */
  enqueue(rawWorkOrList: any, playNow = false): AudioPlayerState {
    const incoming = Array.isArray(rawWorkOrList) ? rawWorkOrList : [rawWorkOrList]
    const normalized = incoming.map(normalizeWork).filter(Boolean) as AudioWork[]
    if (normalized.length === 0) return this.state

    const existingIds = new Set(this.state.queue.map((item) => item.id))
    const mergedQueue = [...this.state.queue]
    for (const item of normalized) {
      if (!existingIds.has(item.id)) {
        existingIds.add(item.id)
        mergedQueue.push(item)
      }
    }

    if (playNow) {
      return this.play(normalized[0], mergedQueue)
    }
    this.patchState({ queue: mergedQueue })
    return this.state
  }

  /** 销毁底层音频实例并重置初始化标记（用于退出登录或生命周期清理） */
  destroy(): void {
    try {
      this.bgManager?.stop?.()
    } catch {
      // ignore
    }
    try {
      this.innerAudio?.stop?.()
      this.innerAudio?.destroy?.()
    } catch {
      // ignore
    }
    this.bgManager = null
    this.innerAudio = null
    this.initialized = false
    this.lastTimeUpdateAt = 0
    this.lastTimeUpdateSec = -1
    this.reset()
  }

  /** 重置播放器状态（主要用于单元测试） */
  reset(): void {
    this.lastTimeUpdateAt = 0
    this.lastTimeUpdateSec = -1
    this.state = {
      currentWork: null,
      queue: [],
      currentIndex: -1,
      isPlaying: false,
      currentTime: 0,
      duration: 0,
      progressPercent: 0,
      activeLyricIndex: -1
    }
    this.syncToStore()
  }
}

/** 全局音频播放单例 */
export const audioPlayer = new AudioPlayerManager()
