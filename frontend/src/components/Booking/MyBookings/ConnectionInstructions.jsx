import React from 'react';
import { useTranslation } from 'react-i18next';
import { Link as RouterLink } from 'react-router-dom';
import { Alert, Button, CopyButton, Group, Stack, Text } from '@mantine/core';
import { IconAlertTriangle, IconCheck, IconCopy } from '@tabler/icons-react';
import classes from './MyBookings.module.css';

const COPIED_FEEDBACK_MILLISECONDS = 2000;

const ConnectionInstructions = ({ instructions, sshKeys }) => {
  const { t } = useTranslation();

  if (!instructions) {
    return (
      <Text size="sm" c="dimmed">
        {t('myBookings.noConnectionInstructions')}
      </Text>
    );
  }

  if (!instructions.command) {
    return (
      <Text>
        {t(instructions.messageKey, {
          port: instructions.values.port || '—',
          vlan: instructions.values.vlan || t('myBookings.vlanNotSet')
        })}
      </Text>
    );
  }

  return (
    <Stack gap="sm">
      <div className={classes.commandBox}>
        <code className={classes.command}>{instructions.command}</code>
        <CopyButton value={instructions.command} timeout={COPIED_FEEDBACK_MILLISECONDS}>
          {({ copied, copy }) => (
            <Button
              variant="subtle"
              size="xs"
              onClick={copy}
              leftSection={copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
              aria-live="polite"
            >
              {copied ? t('myBookings.copied') : t('myBookings.copyCommand')}
            </Button>
          )}
        </CopyButton>
      </div>

      {sshKeys.length > 0 ? (
        <Text size="sm" c="dimmed">
          {t('myBookings.keysInjected', { labels: sshKeys.map((key) => key.label).join(', ') })}
        </Text>
      ) : (
        <Alert variant="light" color="yellow" icon={<IconAlertTriangle size={18} />} py="xs">
          <Group justify="space-between" gap="sm">
            <Text size="sm" c="inherit">
              {t('myBookings.noSshKeys')}
            </Text>
            <Button component={RouterLink} to="/profile" size="xs" variant="white" color="dark">
              {t('myBookings.addSshKey')}
            </Button>
          </Group>
        </Alert>
      )}

      <Text size="sm" c="dimmed">
        {t('myBookings.setupGuidance')}
      </Text>
    </Stack>
  );
};

export default ConnectionInstructions;
