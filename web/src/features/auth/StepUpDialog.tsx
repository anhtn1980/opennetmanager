import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent, type Ref } from 'react';
import { useServices } from '../../app/services';
import { useTranslation } from '../../i18n';
import { takeSecret } from './form';
import { createStepUpPrompt, registerStepUp } from './stepUpPrompt';

/**
 * Always mounted (an overlay of the shell). Registers the prompt with the API
 * client and shows a modal password dialog while a call waits for step-up.
 */
export function StepUpDialog() {
  const { client } = useServices();
  const [prompt] = useState(createStepUpPrompt);
  const open = useSyncExternalStore(prompt.subscribe, prompt.isOpen, prompt.isOpen);
  const dialog = useRef<HTMLDialogElement>(null);

  useEffect(() => registerStepUp(client, prompt), [client, prompt]);

  useEffect(() => {
    const element = dialog.current;
    if (element === null) return;
    // showModal keeps the focus inside the dialog and closes it on Escape.
    if (open && !element.open) element.showModal();
    if (!open && element.open) element.close();
  }, [open]);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    prompt.submit(takeSecret(event.currentTarget, 'password'));
  }

  return (
    <StepUpForm
      ref={dialog}
      open={open}
      onSubmit={submit}
      onCancel={() => prompt.cancel()}
    />
  );
}

export function StepUpForm({
  ref,
  open,
  onSubmit,
  onCancel,
}: {
  ref?: Ref<HTMLDialogElement>;
  open: boolean;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  return (
    <dialog
      ref={ref}
      className="step-up"
      aria-labelledby="step-up-title"
      aria-describedby="step-up-body"
      onCancel={(event) => {
        // Escape: answer the prompt, then let React close the dialog.
        event.preventDefault();
        onCancel();
      }}
    >
      {open && (
        <form className="auth-form" onSubmit={onSubmit} noValidate>
          <h2 id="step-up-title">{t('auth:stepUp.title')}</h2>
          <p id="step-up-body">{t('auth:stepUp.body')}</p>
          <label htmlFor="step-up-password">{t('auth:fields.currentPassword')}</label>
          <input
            id="step-up-password"
            name="password"
            type="password"
            autoComplete="current-password"
            required
            autoFocus
          />
          <div className="auth-actions">
            <button type="submit">{t('auth:stepUp.submit')}</button>
            <button type="button" onClick={onCancel}>
              {t('auth:stepUp.cancel')}
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}
