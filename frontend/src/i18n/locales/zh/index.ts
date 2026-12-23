import openaiRelogin from './openaiRelogin'
import pelicanTests from './pelicanTests'
import pelicanShowcase from './pelicanShowcase'
import siwc from './siwc'
import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import tasks from './tasks'
import admin from './admin'
import misc from './misc'
import autoConfig from './autoConfig'
import qualityOps from './qualityOps'

export default {
  openaiRelogin,
  pelicanTests,
  pelicanShowcase,
  autoConfig,
  qualityOps,
  siwc,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  ...tasks,
  admin,
  ...misc,
}
