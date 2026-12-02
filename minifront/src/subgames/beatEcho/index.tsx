// minifront/src/subgames/beatEcho/index.tsx
import { useCallback, useRef, useState } from 'react'
import { View, Text, Button } from '@tarojs/components'
import Taro, {
  useDidHide,
  useLoad,
  useShareAppMessage,
  useShareTimeline,
  useUnload
} from '@tarojs/taro'
import { getCurrentAppId } from '@/utils/request'
import './index.scss'

/** 节拍按钮配置 */
interface PadConfig {
  label: string
  tone: string
}

/** 难度模式配置 */
interface DifficultyOption {
  key: 'relaxed' | 'normal' | 'fast'
  label: string
  hint: string
  baseDelay: number
  minDelay: number
  acceleration: number
  multiplier: number
}

type GameStatus = 'idle' | 'showing' | 'input' | 'round_complete' | 'game_over'

const PAD_COUNT = 4
const ACTIVE_TIME = 300

const PADS: PadConfig[] = [
  { label: '低音', tone: '/subgames/assets/beat-low.mp3' },
  { label: '和弦', tone: '/subgames/assets/beat-mid.mp3' },
  { label: '高音', tone: '/subgames/assets/beat-high.mp3' },
  { label: '亮音', tone: '/subgames/assets/beat-top.mp3' }
]

const DIFFICULTY_OPTIONS: DifficultyOption[] = [
  { key: 'relaxed', label: '轻松', hint: '慢速熟悉', baseDelay: 720, minDelay: 500, acceleration: 12, multiplier: 1 },
  { key: 'normal', label: '标准', hint: '平衡节奏', baseDelay: 620, minDelay: 390, acceleration: 18, multiplier: 1 },
  { key: 'fast', label: '极速', hint: '快速高分', baseDelay: 500, minDelay: 300, acceleration: 22, multiplier: 2 }
]

/** 生成按当前小程序 AppID 隔离的最高分存储键 */
function getBestScoreStorageKey(mode: DifficultyOption['key']): string {
  const appId = getCurrentAppId() || 'default'
  return `music_game_best_score_${appId}_${mode}`
}

/** 读取指定难度的本地最高分 */
function getStoredBestScore(mode: DifficultyOption['key']): number {
  try {
    const modeScore = Number(Taro.getStorageSync(getBestScoreStorageKey(mode))) || 0
    if (modeScore > 0 || mode !== 'normal') return modeScore
    const appId = getCurrentAppId() || 'default'
    return Number(Taro.getStorageSync(`music_game_best_score_${appId}`)) || 0
  } catch {
    return 0
  }
}

/** 节拍回声（节奏记忆）独立分包页面 */
export default function BeatEchoGamePage() {
  const [selectedMode, setSelectedMode] = useState<DifficultyOption['key']>('normal')
  const [status, setStatus] = useState<GameStatus>('idle')
  const [message, setMessage] = useState('选择难度，开始挑战')
  const [round, setRound] = useState(0)
  const [score, setScore] = useState(0)
  const [bestScore, setBestScore] = useState(0)
  const [streak, setStreak] = useState(0)
  const [sequence, setSequence] = useState<number[]>([])
  const [inputIndex, setInputIndex] = useState(0)
  const [activePad, setActivePad] = useState(-1)
  const [challengeTarget, setChallengeTarget] = useState(0)
  const [challengeBeaten, setChallengeBeaten] = useState(false)

  // 使用 ref 避免定时器回调中的闭包过期
  const timersRef = useRef<ReturnType<typeof setTimeout>[]>([])
  const padOffTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const tonePlayersRef = useRef<Taro.InnerAudioContext[]>([])
  const stateRef = useRef({
    selectedMode: 'normal' as DifficultyOption['key'],
    status: 'idle' as GameStatus,
    round: 0,
    score: 0,
    bestScore: 0,
    streak: 0,
    sequence: [] as number[],
    inputIndex: 0,
    challengeTarget: 0
  })

  const clearTimers = useCallback(() => {
    timersRef.current.forEach((timer) => clearTimeout(timer))
    timersRef.current = []
    if (padOffTimerRef.current) {
      clearTimeout(padOffTimerRef.current)
      padOffTimerRef.current = null
    }
  }, [])

  const stopAllAudio = useCallback(() => {
    tonePlayersRef.current.forEach((player) => {
      try {
        player.stop()
      } catch {
        // 忽略停止异常
      }
    })
  }, [])

  const schedule = useCallback((callback: () => void, delay: number) => {
    const timer = setTimeout(callback, delay)
    timersRef.current.push(timer)
    return timer
  }, [])

  const getDifficulty = useCallback((mode?: DifficultyOption['key']) => {
    const targetMode = mode || stateRef.current.selectedMode
    return DIFFICULTY_OPTIONS.find((item) => item.key === targetMode) || DIFFICULTY_OPTIONS[1]
  }, [])

  const activatePad = useCallback((padIndex: number) => {
    setActivePad(padIndex)
    const player = tonePlayersRef.current[padIndex]
    if (!player) return
    try {
      player.stop()
      player.play()
    } catch {
      // 忽略偶发音频状态异常
    }
  }, [])

  const beginPlayerTurn = useCallback(() => {
    stateRef.current.status = 'input'
    stateRef.current.inputIndex = 0
    setStatus('input')
    setMessage('按顺序复现')
    setInputIndex(0)
    setActivePad(-1)
  }, [])

  const playSequence = useCallback(
    (seq: number[], currentRound: number) => {
      clearTimers()
      const difficulty = getDifficulty()
      const stepDelay = Math.max(
        difficulty.minDelay,
        difficulty.baseDelay - Math.max(0, currentRound - 1) * difficulty.acceleration
      )
      const activeTime = Math.min(ACTIVE_TIME, stepDelay - 120)

      seq.forEach((padIndex, index) => {
        schedule(() => activatePad(padIndex), index * stepDelay)
        schedule(() => setActivePad(-1), index * stepDelay + activeTime)
      })
      schedule(() => beginPlayerTurn(), seq.length * stepDelay + 100)
    },
    [activatePad, beginPlayerTurn, clearTimers, getDifficulty, schedule]
  )

  const nextRound = useCallback(() => {
    const nextSeq = [...stateRef.current.sequence, Math.floor(Math.random() * PAD_COUNT)]
    const nextRoundNum = stateRef.current.round + 1

    stateRef.current.sequence = nextSeq
    stateRef.current.round = nextRoundNum
    stateRef.current.status = 'showing'
    stateRef.current.inputIndex = 0

    setSequence(nextSeq)
    setRound(nextRoundNum)
    setStatus('showing')
    setMessage('听节拍')
    setInputIndex(0)
    setActivePad(-1)

    playSequence(nextSeq, nextRoundNum)
  }, [playSequence])

  const startGame = useCallback(() => {
    clearTimers()
    stateRef.current.status = 'idle'
    stateRef.current.round = 0
    stateRef.current.score = 0
    stateRef.current.streak = 0
    stateRef.current.sequence = []
    stateRef.current.inputIndex = 0

    setStatus('idle')
    setMessage('听清每一个节拍')
    setRound(0)
    setScore(0)
    setStreak(0)
    setSequence([])
    setInputIndex(0)
    setActivePad(-1)
    setChallengeBeaten(false)

    nextRound()
  }, [clearTimers, nextRound])

  const finishGame = useCallback(() => {
    clearTimers()
    const beaten =
      stateRef.current.challengeTarget > 0 &&
      stateRef.current.score >= stateRef.current.challengeTarget

    stateRef.current.status = 'game_over'
    setStatus('game_over')
    setMessage(beaten ? '挑战成功' : '节拍中断')
    setActivePad(-1)
    setChallengeBeaten(beaten)
  }, [clearTimers])

  const selectDifficulty = useCallback((mode: DifficultyOption['key']) => {
    if (stateRef.current.status !== 'idle' && stateRef.current.status !== 'game_over') return
    if (!DIFFICULTY_OPTIONS.some((item) => item.key === mode)) return
    const stored = getStoredBestScore(mode)
    stateRef.current.selectedMode = mode
    stateRef.current.bestScore = stored
    setSelectedMode(mode)
    setBestScore(stored)
  }, [])

  const tapPad = useCallback(
    (padIndex: number) => {
      if (stateRef.current.status !== 'input') return
      activatePad(padIndex)
      if (padOffTimerRef.current) {
        clearTimeout(padOffTimerRef.current)
      }
      padOffTimerRef.current = setTimeout(() => {
        padOffTimerRef.current = null
        setActivePad(-1)
      }, ACTIVE_TIME)

      if (padIndex !== stateRef.current.sequence[stateRef.current.inputIndex]) {
        finishGame()
        return
      }

      const nextInputIndex = stateRef.current.inputIndex + 1
      if (nextInputIndex < stateRef.current.sequence.length) {
        stateRef.current.inputIndex = nextInputIndex
        setInputIndex(nextInputIndex)
        return
      }

      const difficulty = getDifficulty()
      const nextScore = stateRef.current.score + stateRef.current.round * 10 * difficulty.multiplier
      const nextBest = Math.max(nextScore, stateRef.current.bestScore)
      const nextStreak = stateRef.current.streak + 1
      const beaten = stateRef.current.challengeTarget > 0 && nextScore >= stateRef.current.challengeTarget

      stateRef.current.status = 'round_complete'
      stateRef.current.score = nextScore
      stateRef.current.bestScore = nextBest
      stateRef.current.streak = nextStreak

      setStatus('round_complete')
      setMessage(beaten ? '已超越好友' : '完美复现')
      setScore(nextScore)
      setBestScore(nextBest)
      setStreak(nextStreak)
      setChallengeBeaten(beaten)

      try {
        Taro.setStorageSync(getBestScoreStorageKey(stateRef.current.selectedMode), nextBest)
        if (stateRef.current.selectedMode === 'normal') {
          const appId = getCurrentAppId() || 'default'
          Taro.setStorageSync(`music_game_best_score_${appId}`, nextBest)
        }
      } catch {
        // 忽略存储写入异常
      }

      schedule(() => nextRound(), 680)
    },
    [activatePad, finishGame, getDifficulty, nextRound, schedule]
  )

  useLoad((options) => {
    const rawMode = options?.mode as DifficultyOption['key'] | undefined
    const sharedMode: DifficultyOption['key'] = DIFFICULTY_OPTIONS.some((item) => item.key === rawMode)
      ? (rawMode as DifficultyOption['key'])
      : 'normal'
    const target = Math.max(0, Number(options?.challenge_score) || 0)
    const stored = getStoredBestScore(sharedMode)

    stateRef.current.selectedMode = sharedMode
    stateRef.current.bestScore = stored
    stateRef.current.challengeTarget = target

    setSelectedMode(sharedMode)
    setBestScore(stored)
    setChallengeTarget(target)
    setMessage(target > 0 ? `目标 ${target} 分，准备应战` : '选择难度，开始挑战')

    if (Taro.showShareMenu) {
      Taro.showShareMenu({
        withShareTicket: false,
        menus: ['shareAppMessage', 'shareTimeline']
      } as Parameters<typeof Taro.showShareMenu>[0]).catch(() => {})
    }

    try {
      Taro.setInnerAudioOption?.({ obeyMuteSwitch: false })
    } catch {
      // 忽略音频选项设置异常
    }

    if (Taro.createInnerAudioContext) {
      tonePlayersRef.current = PADS.map((pad) => {
        const player = Taro.createInnerAudioContext()
        player.src = pad.tone
        player.volume = 0.72
        player.onError?.((err) => {
          console.warn('[BeatEcho] 音效播放失败:', pad.tone, err)
        })
        return player
      })
    }
  })

  useDidHide(() => {
    clearTimers()
    stopAllAudio()
    setActivePad(-1)
    if (
      stateRef.current.status === 'showing' ||
      stateRef.current.status === 'input' ||
      stateRef.current.status === 'round_complete'
    ) {
      stateRef.current.status = 'idle'
      setStatus('idle')
      setMessage('已暂停，点击重新开始')
    }
  })

  useUnload(() => {
    clearTimers()
    tonePlayersRef.current.forEach((player) => {
      try {
        player.destroy()
      } catch {
        // 忽略销毁异常
      }
    })
    tonePlayersRef.current = []
  })

  const getShareTitle = () => {
    if (stateRef.current.bestScore > 0) {
      return `我在节拍回声拿到 ${stateRef.current.bestScore} 分，来挑战我的节奏记忆`
    }
    return '节拍回声：听节拍、记顺序，来挑战你的节奏记忆'
  }

  const getShareQuery = () =>
    `challenge_score=${stateRef.current.bestScore}&mode=${stateRef.current.selectedMode}`

  useShareAppMessage(() => ({
    title: getShareTitle(),
    path: `/subgames/beatEcho/index?${getShareQuery()}`
  }))

  useShareTimeline(() => ({
    title: getShareTitle(),
    query: getShareQuery()
  }))

  return (
    <View className='game-page'>
      <View className='game-header'>
        <View className='title-group'>
          <Text className='game-eyebrow'>节奏记忆</Text>
          <Text className='game-title'>节拍回声</Text>
        </View>
        <View className='best-score'>
          <Text className='stat-label'>最佳成绩</Text>
          <Text className='stat-value'>{bestScore}</Text>
        </View>
      </View>

      {challengeTarget > 0 && (
        <View className='challenge-banner'>
          <View className='challenge-copy'>
            <Text className='challenge-label'>好友挑战</Text>
            <Text className='challenge-title'>击败 {challengeTarget} 分</Text>
          </View>
          <Text className={`challenge-state ${challengeBeaten ? 'beaten' : ''}`}>
            {challengeBeaten ? '已超越' : '待完成'}
          </Text>
        </View>
      )}

      {(status === 'idle' || status === 'game_over') && (
        <View className='difficulty-section'>
          <Text className='section-label'>难度</Text>
          <View className='difficulty-picker'>
            {DIFFICULTY_OPTIONS.map((item) => (
              <View
                key={item.key}
                className={`difficulty-option ${selectedMode === item.key ? 'selected' : ''}`}
                onClick={() => selectDifficulty(item.key)}
              >
                <Text className='difficulty-name'>{item.label}</Text>
                <Text className='difficulty-hint'>{item.hint}</Text>
                {item.multiplier > 1 && (
                  <Text className='difficulty-multiplier'>x{item.multiplier}</Text>
                )}
              </View>
            ))}
          </View>
        </View>
      )}

      <View className={`game-stage status-${status}`}>
        <View className='round-display'>
          <View className='round-main'>
            <Text className='round-label'>回合</Text>
            <Text className='round-value'>{round}</Text>
          </View>
          <View className='stage-meta'>
            <Text className='streak-label'>连续 {streak}</Text>
            <View className='score-main'>
              <Text className='round-label'>得分</Text>
              <Text className='score-value'>{score}</Text>
            </View>
          </View>
        </View>
        <View className={`beat-indicator ${status === 'showing' ? 'listening' : ''}`}>
          <View className='beat-line' />
          <View className='beat-core' />
          <View className='beat-line' />
        </View>
        <View className='message-row'>
          <Text className='game-message'>{message}</Text>
          {status === 'input' && (
            <Text className='input-progress'>
              {inputIndex + 1} / {sequence.length}
            </Text>
          )}
        </View>
      </View>

      <View className='pad-grid'>
        {PADS.map((item, index) => (
          <View
            key={item.label}
            className={`game-pad pad-${index} ${activePad === index ? 'active' : ''} ${
              status !== 'input' ? 'locked' : ''
            }`}
            onClick={() => tapPad(index)}
          >
            <View className='pad-topline'>
              <View className='pad-light' />
              <Text className='pad-number'>0{index + 1}</Text>
            </View>
            <Text className='pad-label'>{item.label}</Text>
          </View>
        ))}
      </View>

      {status === 'idle' ? (
        <Button className='start-button' onClick={startGame}>
          开始挑战
        </Button>
      ) : status === 'game_over' ? (
        <View className='result-actions'>
          <Button className='restart-button' onClick={startGame}>
            再来一局
          </Button>
          <Button className='invite-button' openType='share'>
            邀请好友
          </Button>
        </View>
      ) : (
        <View className='playing-status'>
          <View className={`status-dot ${status === 'showing' ? 'pulse' : ''}`} />
          <Text>
            {status === 'showing'
              ? '专心聆听'
              : status === 'input'
                ? '按顺序复现'
                : '准备下一回合'}
          </Text>
        </View>
      )}
    </View>
  )
}
