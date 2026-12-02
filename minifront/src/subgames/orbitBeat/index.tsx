// minifront/src/subgames/orbitBeat/index.tsx
import { useCallback, useRef, useState } from 'react'
import { View, Text, Image, Button } from '@tarojs/components'
import Taro, {
  useDidHide,
  useLoad,
  useShareAppMessage,
  useShareTimeline,
  useUnload
} from '@tarojs/taro'
import { getCurrentAppId } from '@/utils/request'
import './index.scss'

/** 速度模式配置 */
interface SpeedOption {
  key: 'relaxed' | 'normal' | 'fast'
  label: string
  hint: string
  baseDuration: number
  minDuration: number
  acceleration: number
  spawnInterval: number
  minSpawnInterval: number
  coreRadius: number
  outerRadius: number
  noteRadius: number
}

/** 轨道音符实例 */
interface OrbitNote {
  id: string
  angle: number
  duration: number
  spawnedAt: number
  startDistance: number
  distance: number
  x: number
  y: number
  radius: number
  colorIndex: number
  icon: string
}

type DurationMode = 'timed' | 'unlimited'
type GameStatus = 'idle' | 'running' | 'finished'

const SESSION_DURATION = 45000
const FRAME_INTERVAL = 32
const JUDGEMENT_WINDOW = 48

const NOTE_ICONS: string[] = [
  '/subgames/assets/note-eighth.png',
  '/subgames/assets/note-quarter.png',
  '/subgames/assets/note-double.png',
  '/subgames/assets/note-beamed.png'
]

const CORE_SOUND_SRC = '/subgames/assets/beat-top.mp3'
const OUTER_SOUND_SRC = '/subgames/assets/beat-mid.mp3'

const SPEED_OPTIONS: SpeedOption[] = [
  {
    key: 'relaxed',
    label: '舒缓',
    hint: '宽容节奏',
    baseDuration: 4300,
    minDuration: 2600,
    acceleration: 28,
    spawnInterval: 1550,
    minSpawnInterval: 900,
    coreRadius: 5.4,
    outerRadius: 8.4,
    noteRadius: 3
  },
  {
    key: 'normal',
    label: '标准',
    hint: '均衡挑战',
    baseDuration: 3500,
    minDuration: 1900,
    acceleration: 32,
    spawnInterval: 1250,
    minSpawnInterval: 700,
    coreRadius: 6,
    outerRadius: 9,
    noteRadius: 4
  },
  {
    key: 'fast',
    label: '疾速',
    hint: '极限聚心',
    baseDuration: 2850,
    minDuration: 1400,
    acceleration: 36,
    spawnInterval: 1000,
    minSpawnInterval: 540,
    coreRadius: 6.75,
    outerRadius: 9.5,
    noteRadius: 5
  }
]

function getSpeedByKey(key: string): SpeedOption {
  return SPEED_OPTIONS.find((item) => item.key === key) || SPEED_OPTIONS[1]
}

/** 生成按当前小程序 AppID 隔离的最高分存储键 */
function getBestScoreStorageKey(speed: SpeedOption['key']): string {
  const appId = getCurrentAppId() || 'default'
  return `orbit_beat_best_${appId}_${speed}`
}

function getStoredBestScore(speed: SpeedOption['key']): number {
  try {
    return Number(Taro.getStorageSync(getBestScoreStorageKey(speed))) || 0
  } catch {
    return 0
  }
}

function updateNotePosition(note: OrbitNote, progress: number): OrbitNote {
  const radians = (note.angle * Math.PI) / 180
  const distance = note.startDistance * (1 - progress)
  return {
    ...note,
    distance: Math.abs(distance),
    x: 50 + Math.cos(radians) * distance,
    y: 50 + Math.sin(radians) * distance
  }
}

function getNotePositionAt(note: OrbitNote, timestamp: number): OrbitNote {
  const progress = (timestamp - note.spawnedAt) / note.duration
  return updateNotePosition(note, progress)
}

/** 聚心音符独立分包页面 */
export default function OrbitBeatGamePage() {
  const [selectedSpeed, setSelectedSpeed] = useState<SpeedOption['key']>('normal')
  const [durationMode, setDurationMode] = useState<DurationMode>('timed')
  const [status, setStatus] = useState<GameStatus>('idle')
  const [score, setScore] = useState(0)
  const [bestScore, setBestScore] = useState(0)
  const [combo, setCombo] = useState(0)
  const [maxCombo, setMaxCombo] = useState(0)
  const [timeLeft, setTimeLeft] = useState(45)
  const [elapsedSeconds, setElapsedSeconds] = useState(0)
  const [consecutiveMisses, setConsecutiveMisses] = useState(0)
  const [notes, setNotes] = useState<OrbitNote[]>([])
  const [coreRadius, setCoreRadius] = useState(6)
  const [outerRadius, setOuterRadius] = useState(9)
  const [hitFeedback, setHitFeedback] = useState('')
  const [feedbackScore, setFeedbackScore] = useState('')
  const [challengeTarget, setChallengeTarget] = useState(0)
  const [challengeBeaten, setChallengeBeaten] = useState(false)
  const [paceLabel, setPaceLabel] = useState('1.0x')

  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null)
  const feedbackTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const noteIdRef = useRef(0)
  const startedAtRef = useRef(0)
  const lastSpawnAtRef = useRef(0)
  const soundPlayersRef = useRef<{
    core?: Taro.InnerAudioContext
    outer?: Taro.InnerAudioContext
  }>({})

  // 使用 ref 维持高频帧循环与点击判定的实时状态
  const stateRef = useRef({
    selectedSpeed: 'normal' as SpeedOption['key'],
    durationMode: 'timed' as DurationMode,
    status: 'idle' as GameStatus,
    score: 0,
    bestScore: 0,
    combo: 0,
    maxCombo: 0,
    timeLeft: 45,
    consecutiveMisses: 0,
    notes: [] as OrbitNote[],
    coreRadius: 6,
    outerRadius: 9,
    noteRadius: 4,
    challengeTarget: 0
  })

  const stopTimer = useCallback(() => {
    if (timerRef.current) {
      clearInterval(timerRef.current)
      timerRef.current = null
    }
  }, [])

  const showHitFeedback = useCallback((title: string, scoreText: string) => {
    if (feedbackTimerRef.current) {
      clearTimeout(feedbackTimerRef.current)
    }
    setHitFeedback(title)
    setFeedbackScore(scoreText)
    feedbackTimerRef.current = setTimeout(() => {
      setHitFeedback('')
      setFeedbackScore('')
    }, 420)
  }, [])

  const playHitSound = useCallback((hitScore: number) => {
    const player = hitScore === 100 ? soundPlayersRef.current.core : soundPlayersRef.current.outer
    if (!player) return
    try {
      player.stop()
      player.play()
    } catch {
      // 忽略偶发音频状态异常
    }
  }, [])

  const finishGame = useCallback(() => {
    stopTimer()
    const nextBest = Math.max(stateRef.current.score, stateRef.current.bestScore)
    const beaten =
      stateRef.current.challengeTarget > 0 &&
      stateRef.current.score >= stateRef.current.challengeTarget

    try {
      Taro.setStorageSync(getBestScoreStorageKey(stateRef.current.selectedSpeed), nextBest)
    } catch {
      // 忽略存储写入异常
    }

    stateRef.current.status = 'finished'
    stateRef.current.bestScore = nextBest
    stateRef.current.notes = []
    if (stateRef.current.durationMode === 'timed') {
      stateRef.current.timeLeft = 0
    }

    setStatus('finished')
    setBestScore(nextBest)
    setNotes([])
    if (stateRef.current.durationMode === 'timed') {
      setTimeLeft(0)
    }
    setChallengeBeaten(beaten)
  }, [stopTimer])

  const registerMiss = useCallback(
    (count = 1): boolean => {
      const nextMisses = stateRef.current.consecutiveMisses + count
      stateRef.current.consecutiveMisses = nextMisses
      stateRef.current.combo = 0
      setConsecutiveMisses(nextMisses)
      setCombo(0)
      if (nextMisses < 4) return false
      finishGame()
      return true
    },
    [finishGame]
  )

  const createNoteAtAngle = useCallback(
    (angle: number, duration: number, spawnedAt: number): OrbitNote => {
      const radians = (angle * Math.PI) / 180
      const cos = Math.cos(radians)
      const sin = Math.sin(radians)
      const startDistance = 48 / Math.max(Math.abs(cos), Math.abs(sin))
      noteIdRef.current += 1
      const idNum = noteIdRef.current
      return {
        id: `orbit-note-${idNum}`,
        angle,
        duration,
        spawnedAt,
        startDistance,
        distance: startDistance,
        x: 50 + cos * startDistance,
        y: 50 + sin * startDistance,
        radius: stateRef.current.noteRadius,
        colorIndex: idNum % NOTE_ICONS.length,
        icon: NOTE_ICONS[idNum % NOTE_ICONS.length]
      }
    },
    []
  )

  const tick = useCallback(() => {
    if (stateRef.current.status !== 'running') return
    const now = Date.now()
    const elapsedMs = Math.max(0, now - startedAtRef.current)
    if (stateRef.current.durationMode === 'timed' && elapsedMs >= SESSION_DURATION) {
      finishGame()
      return
    }

    let missedCount = 0
    const nextNotes: OrbitNote[] = []
    for (const note of stateRef.current.notes) {
      const progress = (now - note.spawnedAt) / note.duration
      if (progress > 1.14) {
        missedCount += 1
        continue
      }
      nextNotes.push(getNotePositionAt(note, now))
    }

    if (missedCount > 0 && registerMiss(missedCount)) return

    const speed = getSpeedByKey(stateRef.current.selectedSpeed)
    const currentDuration = Math.max(
      speed.minDuration,
      speed.baseDuration - (elapsedMs / 1000) * speed.acceleration
    )
    const spawnInterval = Math.max(
      speed.minSpawnInterval,
      speed.spawnInterval - (elapsedMs / 1000) * 13
    )

    if (now - lastSpawnAtRef.current >= spawnInterval && nextNotes.length < 6) {
      nextNotes.push(createNoteAtAngle(Math.random() * 360, currentDuration, now))
      lastSpawnAtRef.current = now
    }

    stateRef.current.notes = nextNotes
    const nextTimeLeft =
      stateRef.current.durationMode === 'timed'
        ? Math.max(1, Math.ceil((SESSION_DURATION - elapsedMs) / 1000))
        : stateRef.current.timeLeft
    stateRef.current.timeLeft = nextTimeLeft

    setNotes(nextNotes)
    setTimeLeft(nextTimeLeft)
    setElapsedSeconds(Math.floor(elapsedMs / 1000))
    setPaceLabel(`${(speed.baseDuration / currentDuration).toFixed(1)}x`)
  }, [createNoteAtAngle, finishGame, registerMiss])

  const startGame = useCallback(() => {
    stopTimer()
    const startedAt = Date.now()
    const speed = getSpeedByKey(stateRef.current.selectedSpeed)
    startedAtRef.current = startedAt
    lastSpawnAtRef.current = startedAt - speed.spawnInterval

    stateRef.current.status = 'running'
    stateRef.current.score = 0
    stateRef.current.combo = 0
    stateRef.current.maxCombo = 0
    stateRef.current.timeLeft = Math.ceil(SESSION_DURATION / 1000)
    stateRef.current.consecutiveMisses = 0
    stateRef.current.notes = []

    setStatus('running')
    setScore(0)
    setCombo(0)
    setMaxCombo(0)
    setTimeLeft(Math.ceil(SESSION_DURATION / 1000))
    setElapsedSeconds(0)
    setConsecutiveMisses(0)
    setNotes([])
    setHitFeedback('')
    setFeedbackScore('')
    setChallengeBeaten(false)
    setPaceLabel('1.0x')

    tick()
    timerRef.current = setInterval(() => tick(), FRAME_INTERVAL)
  }, [stopTimer, tick])

  const selectSpeed = useCallback((speedKey: SpeedOption['key']) => {
    if (stateRef.current.status === 'running') return
    if (!SPEED_OPTIONS.some((item) => item.key === speedKey)) return
    const speed = getSpeedByKey(speedKey)
    const stored = getStoredBestScore(speedKey)

    stateRef.current.selectedSpeed = speedKey
    stateRef.current.bestScore = stored
    stateRef.current.coreRadius = speed.coreRadius
    stateRef.current.outerRadius = speed.outerRadius
    stateRef.current.noteRadius = speed.noteRadius

    setSelectedSpeed(speedKey)
    setBestScore(stored)
    setCoreRadius(speed.coreRadius)
    setOuterRadius(speed.outerRadius)
  }, [])

  const selectDuration = useCallback((mode: DurationMode) => {
    if (stateRef.current.status === 'running') return
    stateRef.current.durationMode = mode
    setDurationMode(mode)
  }, [])

  const tapCore = useCallback(() => {
    if (stateRef.current.status !== 'running' || !stateRef.current.notes.length) return
    const now = Date.now()
    const liveNotes = stateRef.current.notes.map((note) => {
      const current = getNotePositionAt(note, now)
      const previous = getNotePositionAt(note, now - JUDGEMENT_WINDOW)
      return { ...current, judgementDistance: Math.min(current.distance, previous.distance) }
    })

    let closest = liveNotes[0]
    for (let i = 1; i < liveNotes.length; i += 1) {
      if (liveNotes[i].judgementDistance < closest.judgementDistance) {
        closest = liveNotes[i]
      }
    }

    const latestNow = Date.now()
    const target = getNotePositionAt(closest, latestNow)
    const previousTarget = getNotePositionAt(closest, latestNow - JUDGEMENT_WINDOW)
    const judgementDistance = Math.min(target.distance, previousTarget.distance)

    let hitScore = 0
    if (judgementDistance + target.radius <= stateRef.current.coreRadius) {
      hitScore = 100
    } else if (judgementDistance + target.radius <= stateRef.current.outerRadius) {
      hitScore = 50
    }

    if (!hitScore) {
      showHitFeedback('再靠近', '')
      return
    }

    const nextCombo = stateRef.current.combo + 1
    const comboBonus = Math.min(nextCombo - 1, 10) * 5
    const nextScore = stateRef.current.score + hitScore + comboBonus
    const nextMaxCombo = Math.max(nextCombo, stateRef.current.maxCombo)
    const beaten =
      stateRef.current.challengeTarget > 0 && nextScore >= stateRef.current.challengeTarget
    const remainingNotes = stateRef.current.notes.filter((note) => note.id !== target.id)

    playHitSound(hitScore)

    stateRef.current.notes = remainingNotes
    stateRef.current.score = nextScore
    stateRef.current.combo = nextCombo
    stateRef.current.maxCombo = nextMaxCombo
    stateRef.current.consecutiveMisses = 0

    setNotes(remainingNotes)
    setScore(nextScore)
    setCombo(nextCombo)
    setMaxCombo(nextMaxCombo)
    setConsecutiveMisses(0)
    setChallengeBeaten(beaten)
    showHitFeedback(hitScore === 100 ? '核心命中' : '外环命中', `+${hitScore + comboBonus}`)
  }, [playHitSound, showHitFeedback])

  const endUnlimitedGame = useCallback(() => {
    if (stateRef.current.status !== 'running' || stateRef.current.durationMode !== 'unlimited') return
    finishGame()
  }, [finishGame])

  const prepareGame = useCallback(() => {
    if (stateRef.current.status !== 'finished') return
    stateRef.current.status = 'idle'
    stateRef.current.score = 0
    stateRef.current.combo = 0
    stateRef.current.maxCombo = 0
    stateRef.current.consecutiveMisses = 0

    setStatus('idle')
    setScore(0)
    setCombo(0)
    setMaxCombo(0)
    setElapsedSeconds(0)
    setConsecutiveMisses(0)
    setHitFeedback('')
    setFeedbackScore('')
  }, [])

  useLoad((options) => {
    const rawSpeed = options?.speed as SpeedOption['key'] | undefined
    const initSpeed: SpeedOption['key'] = SPEED_OPTIONS.some((item) => item.key === rawSpeed)
      ? (rawSpeed as SpeedOption['key'])
      : 'normal'
    const target = Math.max(0, Number(options?.challenge_score) || 0)
    const speed = getSpeedByKey(initSpeed)
    const stored = getStoredBestScore(initSpeed)

    stateRef.current.selectedSpeed = initSpeed
    stateRef.current.bestScore = stored
    stateRef.current.challengeTarget = target
    stateRef.current.coreRadius = speed.coreRadius
    stateRef.current.outerRadius = speed.outerRadius
    stateRef.current.noteRadius = speed.noteRadius

    setSelectedSpeed(initSpeed)
    setBestScore(stored)
    setChallengeTarget(target)
    setCoreRadius(speed.coreRadius)
    setOuterRadius(speed.outerRadius)

    try {
      Taro.setInnerAudioOption?.({ obeyMuteSwitch: false })
    } catch {
      // 忽略音频选项设置异常
    }

    if (Taro.createInnerAudioContext) {
      const corePlayer = Taro.createInnerAudioContext()
      corePlayer.src = CORE_SOUND_SRC
      corePlayer.volume = 0.88
      corePlayer.onError?.((err) => {
        console.warn('[OrbitBeat] 核心音效播放失败:', CORE_SOUND_SRC, err)
      })

      const outerPlayer = Taro.createInnerAudioContext()
      outerPlayer.src = OUTER_SOUND_SRC
      outerPlayer.volume = 0.76
      outerPlayer.onError?.((err) => {
        console.warn('[OrbitBeat] 外环音效播放失败:', OUTER_SOUND_SRC, err)
      })

      soundPlayersRef.current = { core: corePlayer, outer: outerPlayer }
    }

    if (Taro.showShareMenu) {
      Taro.showShareMenu({
        withShareTicket: false,
        menus: ['shareAppMessage', 'shareTimeline']
      } as Parameters<typeof Taro.showShareMenu>[0]).catch(() => {})
    }
  })

  useDidHide(() => {
    stopTimer()
    if (feedbackTimerRef.current) {
      clearTimeout(feedbackTimerRef.current)
      feedbackTimerRef.current = null
    }
    Object.values(soundPlayersRef.current).forEach((player) => {
      try {
        player?.stop()
      } catch {
        // 忽略停止异常
      }
    })
    if (stateRef.current.status === 'running') {
      stateRef.current.status = 'idle'
      stateRef.current.score = 0
      stateRef.current.combo = 0
      stateRef.current.maxCombo = 0
      stateRef.current.timeLeft = Math.ceil(SESSION_DURATION / 1000)
      stateRef.current.consecutiveMisses = 0
      stateRef.current.notes = []
      setStatus('idle')
      setScore(0)
      setCombo(0)
      setMaxCombo(0)
      setTimeLeft(Math.ceil(SESSION_DURATION / 1000))
      setElapsedSeconds(0)
      setConsecutiveMisses(0)
      setNotes([])
      setHitFeedback('')
      setFeedbackScore('')
      setPaceLabel('1.0x')
    }
  })

  useUnload(() => {
    stopTimer()
    if (feedbackTimerRef.current) clearTimeout(feedbackTimerRef.current)
    Object.values(soundPlayersRef.current).forEach((player) => {
      try {
        player?.destroy()
      } catch {
        // 忽略销毁异常
      }
    })
    soundPlayersRef.current = {}
  })

  const getShareQuery = () =>
    `challenge_score=${stateRef.current.bestScore}&speed=${stateRef.current.selectedSpeed}`

  const getShareTitle = () => {
    if (stateRef.current.bestScore > 0) {
      return `我在聚心音符拿到 ${stateRef.current.bestScore} 分，等你来挑战`
    }
    return '聚心音符：看准时机，让音符精准落入核心'
  }

  useShareAppMessage(() => ({
    title: getShareTitle(),
    path: `/subgames/orbitBeat/index?${getShareQuery()}`
  }))

  useShareTimeline(() => ({
    title: getShareTitle(),
    query: getShareQuery()
  }))

  return (
    <View className='orbit-page'>
      <View className='orbit-header'>
        <View className='orbit-title-group'>
          <Text className='orbit-eyebrow'>聚心挑战</Text>
          <Text className='orbit-title'>聚心音符</Text>
        </View>
        <View className='best-score'>
          <Text className='meta-label'>最佳</Text>
          <Text className='best-value'>{bestScore}</Text>
        </View>
      </View>

      {challengeTarget > 0 && (
        <View className='challenge-strip'>
          <Text>好友目标 {challengeTarget}</Text>
          <Text className={`challenge-result ${challengeBeaten ? 'done' : ''}`}>
            {challengeBeaten ? '已超越' : '挑战中'}
          </Text>
        </View>
      )}

      {status === 'idle' && (
        <View className='duration-picker'>
          <View
            className={`duration-option ${durationMode === 'timed' ? 'selected' : ''}`}
            onClick={() => selectDuration('timed')}
          >
            45 秒
          </View>
          <View
            className={`duration-option ${durationMode === 'unlimited' ? 'selected' : ''}`}
            onClick={() => selectDuration('unlimited')}
          >
            不限时
          </View>
        </View>
      )}

      {status === 'idle' && (
        <View className='speed-picker'>
          {SPEED_OPTIONS.map((item) => (
            <View
              key={item.key}
              className={`speed-option ${selectedSpeed === item.key ? 'selected' : ''}`}
              onClick={() => selectSpeed(item.key)}
            >
              <Text className='speed-name'>{item.label}</Text>
              <Text className='speed-hint'>{item.hint}</Text>
            </View>
          ))}
        </View>
      )}

      <View className='score-board'>
        <View className='score-block'>
          <Text className='meta-label'>得分</Text>
          <Text className='score-value'>{score}</Text>
        </View>
        <View className='score-block centered'>
          <Text className='meta-label'>连击</Text>
          <Text className='combo-value'>{combo}</Text>
        </View>
        <View className='score-block right'>
          <Text className='meta-label'>
            {durationMode === 'timed' && status === 'running' ? '剩余' : '时长'}
          </Text>
          {durationMode === 'timed' ? (
            <Text className='time-value'>{status === 'running' ? timeLeft : 45}s</Text>
          ) : (
            <Text className='time-value'>{elapsedSeconds}s</Text>
          )}
        </View>
      </View>

      <View className={`note-field status-${status}`} onClick={tapCore}>
        <View className='field-grid grid-one' />
        <View className='field-grid grid-two' />

        {notes.map((item) => (
          <Image
            key={item.id}
            className={`orbiting-note note-color-${item.colorIndex}`}
            src={item.icon}
            mode='aspectFit'
            style={{
              left: `${item.x}%`,
              top: `${item.y}%`,
              width: `${item.radius * 2}%`,
              height: `${item.radius * 2}%`
            }}
          />
        ))}

        <View
          className={`target-center ${hitFeedback === '外环命中' ? 'outer-hit' : ''}`}
          style={{
            width: `${outerRadius * 2}%`,
            height: `${outerRadius * 2}%`
          }}
        >
          <View className='outer-ring' />
          <View
            className={`core-ring ${hitFeedback === '核心命中' ? 'core-hit' : ''}`}
            style={{
              width: `${(coreRadius / outerRadius) * 100}%`,
              height: `${(coreRadius / outerRadius) * 100}%`
            }}
          >
            <View className='core-dot' />
          </View>
        </View>

        {!!hitFeedback && (
          <View className='hit-feedback'>
            <Text className='feedback-title'>{hitFeedback}</Text>
            <Text className='feedback-score'>{feedbackScore}</Text>
          </View>
        )}

        {status !== 'running' && (
          <View className={`field-overlay overlay-${status}`}>
            {status === 'idle' ? (
              <>
                <Text className='overlay-kicker'>双圆判定</Text>
                <Text className='overlay-title'>等待音符完整进入圆环</Text>
              </>
            ) : (
              <>
                <Text className='overlay-kicker'>本局得分</Text>
                <Text className='result-score'>{score}</Text>
                <Text className='overlay-title'>最高连击 {maxCombo}</Text>
              </>
            )}
          </View>
        )}

        {status === 'running' && (
          <>
            <View className='pace-indicator'>
              <Text>{paceLabel}</Text>
            </View>
            <View className='miss-indicator'>MISS {consecutiveMisses} / 4</View>
          </>
        )}
      </View>

      <View className='ring-legend'>
        <View className='legend-item'>
          <View className='legend-dot core' />
          <Text>核心完整包含 · 100</Text>
        </View>
        <View className='legend-item'>
          <View className='legend-dot outer' />
          <Text>外环完整包含 · 50</Text>
        </View>
      </View>

      {status === 'idle' ? (
        <Button className='start-button' onClick={startGame}>
          {durationMode === 'timed' ? '开始 45 秒挑战' : '开始不限时挑战'}
        </Button>
      ) : status === 'finished' ? (
        <>
          <View className='result-actions'>
            <Button className='restart-button' onClick={startGame}>
              再来一局
            </Button>
            <Button className='invite-button' openType='share'>
              邀请挑战
            </Button>
          </View>
          <Button className='adjust-button' onClick={prepareGame}>
            调整模式与速度
          </Button>
        </>
      ) : durationMode === 'unlimited' ? (
        <Button className='endless-stop' onClick={endUnlimitedGame}>
          结束并结算
        </Button>
      ) : (
        <View className='playing-tip'>点击中心圆完成判定</View>
      )}
    </View>
  )
}
