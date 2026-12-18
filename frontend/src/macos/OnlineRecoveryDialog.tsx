import * as Alert from '@radix-ui/react-alert-dialog'
import { AlertTriangle } from 'lucide-react'
import React from 'react'
import '../i18n/domains/wizard.gen'
import { t } from '../i18n'
import { Locale } from '../types'
import { api } from '../wails'
import { useEffect, useState } from 'react'
import { AppleSLAConfirmDialog } from '../components/AppleSLAConfirmDialog'
import { Button } from '../ui/controls'
import { PopupSelect } from '../ui/settings'

interface Props {
  locale: Locale
  name: string
  onCancel: () => void
  onConfirm: () => void
  version: string
  onVersionChange: (version: string) => void
}

export const OnlineRecoveryDialog: React.FC<Props> = ({ locale, name, onCancel, onConfirm, version, onVersionChange }) => {
  const [releases, setReleases] = useState<Array<{name: string; major: number}> | null>(null)
  const [loadFailed, setLoadFailed] = useState(false)
  const [slaOpen, setSlaOpen] = useState(false)
  const loadReleases = () => {
    setReleases(null)
    setLoadFailed(false)
    api.ListOnlineReleases()
      .then((items) => setReleases(items ?? []))
      .catch(() => { setReleases([]); setLoadFailed(true) })
  }
  useEffect(() => { loadReleases() }, [])
  return (
  <Alert.Root open onOpenChange={(open) => { if (!open) onCancel() }}>
    <Alert.Portal>
      <Alert.Overlay className="overlay" />
      <Alert.Content className="dialog rg-p-dialog sm" data-tone="neutral">
        <div className="dialog-body">
          <Alert.Title className="dialog-title">{t(locale, 'onlineRecoveryTitle')}</Alert.Title>
          <Alert.Description className="dialog-desc">
            {t(locale, 'onlineRecoveryDesc', { name })}
          </Alert.Description>
          {releases === null ? (
            <div className="dialog-desc" role="status">{t(locale, 'onlineInstallerLoading')}</div>
          ) : loadFailed ? (
            <div className="notice notice-error" role="alert">
              <span className="notice-main"><AlertTriangle size={15} className="notice-icon" aria-hidden="true" /><span>{t(locale, 'onlineInstallerLoadFailed')}</span></span>
              <Button onClick={loadReleases}>{t(locale, 'onlineInstallerRetry')}</Button>
            </div>
          ) : releases.length === 0 ? (
            <div className="dialog-desc" role="status">{t(locale, 'onlineInstallerNone')}</div>
          ) : (
            <div className="field"><span>{t(locale, 'onlineInstallerTitle')}</span><PopupSelect label={t(locale, 'onlineInstallerTitle')} value={version} onChange={onVersionChange} options={releases.map((release) => ({ value: String(release.major), label: release.name }))} /></div>
          )}
        </div>
        <div className="dialog-foot">
          <Alert.Cancel asChild>
            <button type="button" className="btn rg-p-button">{t(locale, 'cancel')}</button>
          </Alert.Cancel>
          <button type="button" className="btn rg-p-button btn-primary" disabled={!releases?.length || loadFailed} onClick={() => setSlaOpen(true)}>
              {t(locale, 'onlineRecoveryConfirm')}
          </button>
        </div>
      </Alert.Content>
    </Alert.Portal>
    {slaOpen && (
      <AppleSLAConfirmDialog
        locale={locale}
        confirmLabel={t(locale, 'onlineRecoveryConfirm')}
        onCancel={() => setSlaOpen(false)}
        onConfirm={() => { setSlaOpen(false); onConfirm() }}
      />
    )}
  </Alert.Root>
  )
}
