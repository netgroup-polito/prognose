import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Badge, Button, Center, Group, Loader, Paper, Stack, Text, TextInput, Textarea, Tooltip } from '@mantine/core';
import { IconDeviceFloppy, IconKey, IconPencil, IconPlus, IconTrash, IconX } from '@tabler/icons-react';
import { addSshKey, deleteSshKey, getSshKeys, updateSshKey } from '../../services/userService';
import useApiError from '../../hooks/useApiError';
import classes from './Profile.module.css';

const LEGACY_KEY_LABEL = 'Default';
const SHOWN_KEY_CHARACTERS = 40;
const PUBLIC_KEY_PATTERN = /^(ssh|ecdsa|sk)-[\w@.-]+\s+[A-Za-z0-9+/]{20,}={0,3}(\s+\S+)?$/;

const isAcceptedKey = (keyContent) => PUBLIC_KEY_PATTERN.test(keyContent.trim());

/**
 * Lists the SSH public keys saved on the server for the current user and lets them add,
 * edit and delete keys.
 * @param {Object} props
 * @param {Function} props.onNotify - Called with a message and a severity after each change
 * @returns {JSX.Element} The wallet
 */
const SshKeyWallet = ({ onNotify }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [keys, setKeys] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [editingKeyId, setEditingKeyId] = useState(null);
  const [keyLabel, setKeyLabel] = useState('');
  const [keyContent, setKeyContent] = useState('');
  const [keyError, setKeyError] = useState('');
  const [labelError, setLabelError] = useState('');
  const form = useRef(null);

  const loadKeys = useCallback(async () => {
    setIsLoading(true);
    try {
      await withErrorHandling(
        async () => {
          const savedKeys = await getSshKeys();
          if (savedKeys) setKeys(savedKeys);
        },
        { showError: false }
      );
    } finally {
      setIsLoading(false);
    }
  }, [withErrorHandling]);

  useEffect(() => {
    loadKeys();
  }, [loadKeys]);

  const resetForm = () => {
    setEditingKeyId(null);
    setKeyLabel('');
    setKeyContent('');
    setKeyError('');
    setLabelError('');
  };

  const startEditing = (key) => {
    setEditingKeyId(key.id);
    setKeyLabel(key.label);
    setKeyContent(key.sshPublicKey);
    setKeyError('');
    setLabelError('');
    form.current?.scrollIntoView({ behavior: 'smooth' });
  };

  const rememberKey = (savedKey) =>
    setKeys((previous) =>
      previous.some((key) => key.id === savedKey.id)
        ? previous.map((key) => (key.id === savedKey.id ? savedKey : key))
        : [...previous, savedKey]
    );

  const findKeyWithSameLabel = () =>
    keys.find((key) => key.id !== editingKeyId && key.label.trim().toLowerCase() === keyLabel.trim().toLowerCase());

  const saveKey = async () => {
    const keyWithSameLabel = findKeyWithSameLabel();
    if (keyWithSameLabel) {
      setLabelError(t('profile.duplicateKeyLabel', { label: keyWithSameLabel.label }));
      return;
    }
    if (!isAcceptedKey(keyContent)) {
      setKeyError(t('profile.invalidKeyFormat'));
      return;
    }
    setIsSubmitting(true);
    try {
      await withErrorHandling(
        async () => {
          if (editingKeyId) {
            rememberKey(await updateSshKey(editingKeyId, { label: keyLabel, sshPublicKey: keyContent }));
            onNotify(t('profile.sshKeyUpdated'));
          } else {
            rememberKey(await addSshKey(keyLabel, keyContent));
            onNotify(t('profile.sshKeyAdded'));
          }
          resetForm();
        },
        { errorMessage: t('profile.sshKeySaveError') }
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  const removeKey = async (keyId) => {
    if (!window.confirm(t('profile.confirmDeleteSshKey'))) return;
    await withErrorHandling(
      async () => {
        await deleteSshKey(keyId);
        setKeys((previous) => previous.filter((key) => key.id !== keyId));
        if (editingKeyId === keyId) resetForm();
        onNotify(t('profile.sshKeyDeleted'));
      },
      { errorMessage: t('profile.sshKeyDeleteError') }
    );
  };

  const renderKeys = () => {
    if (isLoading) {
      return (
        <Center py="sm">
          <Loader size="sm" />
        </Center>
      );
    }
    if (keys.length === 0) {
      return (
        <Text size="sm" c="dimmed">
          {t('profile.noKeysFound')}
        </Text>
      );
    }
    return (
      <Paper withBorder className={classes.keyList}>
        {keys.map((key) => {
          const isLegacy = key.label === LEGACY_KEY_LABEL;
          return (
            <div key={key.id} className={classes.keyRow}>
              <IconKey
                size={18}
                color={isLegacy ? 'var(--mantine-color-dimmed)' : 'var(--mantine-primary-color-filled)'}
              />
              <div className={classes.keyText}>
                <Group gap="xs">
                  <Text size="sm" fw={500}>
                    {key.label}
                  </Text>
                  {isLegacy && (
                    <Badge size="xs" color="gray" variant="light" tt="none">
                      {t('profile.legacyKey')}
                    </Badge>
                  )}
                </Group>
                <Text size="xs" c="dimmed" ff="monospace" truncate="end">
                  {key.sshPublicKey ? `${key.sshPublicKey.substring(0, SHOWN_KEY_CHARACTERS)}...` : '...'}
                </Text>
              </div>
              <Tooltip label={t('common.edit')}>
                <ActionIcon variant="subtle" color="gray" aria-label={t('common.edit')} onClick={() => startEditing(key)}>
                  <IconPencil size={16} />
                </ActionIcon>
              </Tooltip>
              <Tooltip label={t('common.delete')}>
                <ActionIcon variant="subtle" color="red" aria-label={t('common.delete')} onClick={() => removeKey(key.id)}>
                  <IconTrash size={16} />
                </ActionIcon>
              </Tooltip>
            </div>
          );
        })}
      </Paper>
    );
  };

  return (
    <Stack gap="md">
      {renderKeys()}

      <div ref={form} className={editingKeyId ? `${classes.keyForm} ${classes.editingKeyForm}` : classes.keyForm}>
        <Text size="sm" fw={600}>
          {editingKeyId ? t('profile.editingKey') : t('profile.addUpdateKey')}
        </Text>
        <TextInput
          label={t('profile.keyLabelPlaceholder')}
          description={labelError ? null : t('profile.keyLabelHelp')}
          value={keyLabel}
          error={labelError}
          onChange={(changeEvent) => {
            setKeyLabel(changeEvent.currentTarget.value);
            setLabelError('');
          }}
        />
        <Textarea
          label={t('profile.sshPublicKey')}
          placeholder="ssh-rsa AAAA..."
          autosize
          minRows={2}
          classNames={{ input: classes.keyInput }}
          value={keyContent}
          error={keyError}
          onChange={(changeEvent) => {
            setKeyContent(changeEvent.currentTarget.value);
            setKeyError('');
          }}
        />
        <Group justify="flex-end" gap="xs">
          {editingKeyId && (
            <Button variant="default" size="sm" leftSection={<IconX size={16} />} onClick={resetForm}>
              {t('common.cancel')}
            </Button>
          )}
          <Button
            size="sm"
            leftSection={editingKeyId ? <IconDeviceFloppy size={16} /> : <IconPlus size={16} />}
            loading={isSubmitting}
            disabled={!keyLabel || !keyContent}
            onClick={saveKey}
          >
            {editingKeyId ? t('profile.updateKey') : t('profile.addToWallet')}
          </Button>
        </Group>
      </div>
    </Stack>
  );
};

export default SshKeyWallet;
