import { shallowRef } from 'vue'
import { Hosts } from './desktop'
import { rawMessage } from './errors'

export const encryptCredentials = shallowRef(false)
export const credentialEncryptionLoaded = shallowRef(false)

let generation = 0

export function isVaultLockedError(error: unknown): boolean {
  return rawMessage(error) === '请先解锁凭据库'
}

export async function loadCredentialEncryption(): Promise<boolean> {
  const gen = ++generation
  try {
    const encrypted = await Hosts.CredentialEncryption()
    if (gen === generation) {
      encryptCredentials.value = !!encrypted
      credentialEncryptionLoaded.value = true
    }
    return !!encrypted
  } catch {
    return encryptCredentials.value
  }
}

export async function setCredentialEncryption(encrypted: boolean): Promise<void> {
  const gen = ++generation
  await Hosts.SetCredentialEncryption(encrypted)
  if (gen === generation) {
    encryptCredentials.value = encrypted
    credentialEncryptionLoaded.value = true
  }
}
