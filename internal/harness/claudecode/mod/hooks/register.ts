import type { Register } from 'claude-code'

export const register: Register = on => {
  on('session.start', async ($, e, next) => {
    await $.command.register({ name: 'barn-send', description: 'Deliver text to another session: /barn-send <session id> <text>' })
    return next(e)
  })

  on('command.run', { command: 'barn-send' }, async ($, e) => {
    const m = e.args.match(/^\s*(\S+)\s+([\s\S]+)$/)
    if (!m) return { text: 'usage: /barn-send <session id> <text>', isTextDisplayOnly: true, exitCode: 2 }
    const sent = await $.session.send({ to: { sessionId: m[1] }, text: m[2] })
    return sent.isDelivered
      ? { text: 'delivered', isTextDisplayOnly: true, exitCode: 0 }
      : { text: 'not delivered: ' + sent.reason, isTextDisplayOnly: true, exitCode: 1 }
  })
}
