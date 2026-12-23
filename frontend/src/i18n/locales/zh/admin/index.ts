import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import promptAudit from './promptAudit'
import plugins from './plugins'
import bpsAccounts from './bpsAccounts'

const accountTranslations = {
  ...accounts,
  accounts: {
    ...accounts.accounts,
    openai: { ...accounts.accounts.openai, ...bpsAccounts.openai },
    oauth: {
      ...accounts.accounts.oauth,
      openai: { ...accounts.accounts.oauth.openai, ...bpsAccounts.oauth }
    },
    bpsCredentialState: bpsAccounts.credentialState
  }
}

export default {
  ...overview,
  ...channels,
  ...accountTranslations,
  ...resources,
  ...ops,
  ...settings,
  ...audit,
  ...promptAudit,
  ...plugins,
}
