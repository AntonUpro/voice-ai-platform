import { Api, type HttpResponse, type RpcStatus } from './generated/Api'

export const identity = new Api().api
export const sessionChanges = new BroadcastChannel('identity-session')

export function requestError(error: unknown) {
  if (!(error instanceof Response))
    return 'Не удалось связаться с сервером. Проверьте подключение и повторите попытку.'
  switch (error.status) {
    case 429: {
      const message = (error as HttpResponse<unknown, RpcStatus>).error?.message
      if (message?.startsWith('Достигнут лимит')) return message
      return 'Слишком много запросов. Подождите и попробуйте ещё раз.'
    }
    case 403:
      return 'Запрос отклонён. Откройте кабинет с основного адреса платформы.'
    default:
      return 'Сервис временно недоступен. Попробуйте ещё раз.'
  }
}

export function passwordRejected(response: Response) {
  const { error } = response as HttpResponse<unknown, RpcStatus>
  return error?.message?.startsWith('password must')
}

// Keep the fragment only in this tab's memory while the recipient signs in.
export const invitationLink = { id: '', token: '' }
