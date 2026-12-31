const longName = 'Северный центр обслуживания клиентов и сопровождения региональных партнёров'
export const organizations = [
  { id: 'c2b1da36-717e-409d-b754-a94c230d58fc', name: 'Северный центр' },
  { id: 'f023c3ad-0314-4074-9729-70de297267d4', name: longName },
  { id: '8c211155-763e-4d90-8580-8782946be570', name: longName },
]

export type Scenario = { id: string; name: string; published: boolean; archived: boolean }

export function demoScenarios(): Scenario[] {
  return [
    'Подтверждение заказа',
    'Напоминание о записи',
    'Оценка качества обслуживания',
    'Согласование доставки',
    'Обратный звонок',
    'Запись на консультацию',
    'Продление подписки',
  ].map((name, i) => ({ id: String(i), name, published: i % 3 !== 1, archived: false }))
}
