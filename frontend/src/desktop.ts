export { Service as Crashes, type Entry as CrashEntry } from '../bindings/github.com/kannafay/termigo/internal/crash'
export { Service as Updates } from '../bindings/github.com/kannafay/termigo/internal/update'
export {
  Service as Config,
  type CustomProxy,
  type CustomProxyUpdate,
  type Profile,
  type ProxyConfig,
  type ProxyCoreRelease,
  type ProxyCoreState,
  type ProxyCoresSnapshot,
  type ProxyNode,
  type ProxyNodeImportResult,
  type ProxyNodeSnapshot,
  type ProxyNodeTestResult,
  type ProxySubscription,
  type ProxySubscriptionResult,
  type ProxyUpdate,
  type SystemProxyInfo,
} from '../bindings/github.com/kannafay/termigo/internal/config'
export { Opener, type Program } from '../bindings/github.com/kannafay/termigo/internal/files'
export type {
  Directory,
  Entry,
  FileDiff,
  Progress,
  TextDocument,
  TextEdit,
  TransferRequest,
  TransferResult,
} from '../bindings/github.com/kannafay/termigo/internal/files'
export {
  Service as Hosts,
  type Host,
  type HostOrder,
  type Forward,
  type CredentialEdit,
  type SSHConfigEntry,
  type SSHConfigPreview,
} from '../bindings/github.com/kannafay/termigo/internal/host'
export {
  Service as Sessions,
  type ArchiveRequest,
  type GitBranch,
  type GitCommit,
  type GitFile,
  type GitStatus,
  type GitRequest,
  type LocalShell,
  type Login,
  type OpenResult,
  type RemoteSearchHit,
  type ServerMetrics,
} from '../bindings/github.com/kannafay/termigo/internal/session'

export { message } from './errors.ts'
