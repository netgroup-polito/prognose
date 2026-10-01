import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Badge, Button, Divider, Group, Loader, Modal, Paper, Switch, Text, Tooltip } from '@mantine/core';
import { IconLink, IconPencil, IconPlayerPlay, IconTrash } from '@tabler/icons-react';
import { deleteWebhook, testWebhook, updateWebhook } from '../../../services/webhookService';
import { getEventTypeName } from '../../../models/webhook';
import useApiError from '../../../hooks/useApiError';
import { useSite } from '../../../context/SiteContext';
import classes from '../Admin.module.css';

const WebhookList = ({ webhooks, onEdit, onSave, onDeleted, onShowNotification }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { sites } = useSite();
  const [webhookToDelete, setWebhookToDelete] = useState(null);
  const [isDeleting, setIsDeleting] = useState(false);
  const [testingWebhookId, setTestingWebhookId] = useState(null);
  const [togglingWebhookId, setTogglingWebhookId] = useState(null);

  const handleDeleteWebhook = async () => {
    setIsDeleting(true);
    try {
      await withErrorHandling(
        async () => {
          const result = await deleteWebhook(webhookToDelete.id);
          if (result.success) onDeleted(webhookToDelete.name);
          setWebhookToDelete(null);
        },
        { errorMessage: t('webhooks.unableToDeleteWebhook', { name: webhookToDelete.name }), showError: true }
      );
    } finally {
      setIsDeleting(false);
    }
  };

  const handleTestWebhook = async (webhook) => {
    setTestingWebhookId(webhook.id);
    try {
      await withErrorHandling(
        async () => {
          const result = await testWebhook(webhook.id);
          if (result.success) onShowNotification(t('webhooks.testWebhookSuccess', { name: webhook.name }), 'success');
        },
        { errorMessage: t('webhooks.testWebhookError', { name: webhook.name }), showError: true }
      );
    } finally {
      setTestingWebhookId(null);
    }
  };

  const handleToggleEnabled = async (webhook) => {
    setTogglingWebhookId(webhook.id);
    try {
      await withErrorHandling(
        async () => {
          const result = await updateWebhook(webhook.id, { ...webhook, enabled: !webhook.enabled });
          if (result?.id) {
            onShowNotification(
              webhook.enabled
                ? t('webhooks.webhookDisabled', { name: webhook.name })
                : t('webhooks.webhookEnabled', { name: webhook.name }),
              'success'
            );
          }
          onSave(webhook);
        },
        { errorMessage: t('webhooks.unableToUpdateWebhook', { name: webhook.name }), showError: true }
      );
    } finally {
      setTogglingWebhookId(null);
    }
  };

  const siteNameOf = (siteId) => sites?.find((site) => site.id === siteId)?.name || siteId;

  const describeSites = (webhook) => {
    if (!webhook.readOnly) return webhook.siteName || webhook.siteId;
    if (!webhook.siteIds?.length) return t('webhooks.everySite');
    return webhook.siteIds.map(siteNameOf).join(', ');
  };

  const eventTypesOf = (webhook) => webhook.eventTypes ?? [webhook.eventType];

  if (webhooks.length === 0) {
    return (
      <Text c="dimmed" ta="center" py="xl">
        {t('webhooks.noWebhooksFound')}
      </Text>
    );
  }

  return (
    <>
      <div className={classes.cardGrid}>
        {webhooks.map((webhook) => {
          const enabledLabel = webhook.enabled ? t('webhooks.enabled') : t('webhooks.disabled');
          return (
            <Paper key={webhook.id} withBorder radius="md" p="md">
              <Group justify="space-between" wrap="nowrap" mb="sm">
                <Text fw={600} size="lg" truncate="end">
                  {webhook.name}
                </Text>
                {!webhook.readOnly &&
                  (togglingWebhookId === webhook.id ? (
                    <Loader size="xs" />
                  ) : (
                    <Tooltip label={enabledLabel}>
                      <Switch
                        checked={webhook.enabled}
                        aria-label={enabledLabel}
                        onChange={() => handleToggleEnabled(webhook)}
                      />
                    </Tooltip>
                  ))}
              </Group>

              <Group gap="xs" wrap="nowrap" mb="sm">
                <IconLink size={16} color="var(--mantine-color-dimmed)" />
                <Tooltip label={webhook.url}>
                  <Text size="sm" truncate="end">
                    {webhook.url}
                  </Text>
                </Tooltip>
              </Group>

              <Group gap={6} mb="sm">
                {eventTypesOf(webhook).map((eventType) => (
                  <Badge key={eventType} variant="light">
                    {getEventTypeName(eventType)}
                  </Badge>
                ))}
              </Group>

              <Text size="xs" c="dimmed">
                {t('webhooks.siteName')}: {describeSites(webhook)}
              </Text>
              {webhook.readOnly && (
                <Text size="xs" c="dimmed">
                  {t('webhooks.resourceTypes')}:{' '}
                  {webhook.resourceTypeNames?.length
                    ? webhook.resourceTypeNames.join(', ')
                    : t('webhooks.everyResourceType')}
                </Text>
              )}

              <Divider my="sm" />

              <Group justify="flex-end" gap={4}>
                <Tooltip label={t('webhooks.testWebhook')}>
                  <ActionIcon
                    variant="subtle"
                    aria-label={t('webhooks.testWebhook')}
                    loading={testingWebhookId === webhook.id}
                    onClick={() => handleTestWebhook(webhook)}
                  >
                    <IconPlayerPlay size={18} />
                  </ActionIcon>
                </Tooltip>
                {!webhook.readOnly && (
                  <>
                    <Tooltip label={t('webhooks.editWebhook')}>
                      <ActionIcon variant="subtle" aria-label={t('webhooks.editWebhook')} onClick={() => onEdit(webhook)}>
                        <IconPencil size={18} />
                      </ActionIcon>
                    </Tooltip>
                    <Tooltip label={t('webhooks.deleteWebhook')}>
                      <ActionIcon
                        variant="subtle"
                        color="red"
                        aria-label={t('webhooks.deleteWebhook')}
                        onClick={() => setWebhookToDelete(webhook)}
                      >
                        <IconTrash size={18} />
                      </ActionIcon>
                    </Tooltip>
                  </>
                )}
              </Group>
            </Paper>
          );
        })}
      </div>

      <Modal
        opened={Boolean(webhookToDelete)}
        onClose={() => setWebhookToDelete(null)}
        title={t('webhooks.confirmDeleteTitle')}
        closeButtonProps={{ 'aria-label': t('common.close') }}
      >
        <Text>{t('webhooks.confirmDeleteMessage', { name: webhookToDelete?.name })}</Text>
        <Group justify="flex-end" gap="xs" mt="lg">
          <Button variant="default" onClick={() => setWebhookToDelete(null)} disabled={isDeleting}>
            {t('common.cancel')}
          </Button>
          <Button color="red" onClick={handleDeleteWebhook} loading={isDeleting}>
            {t('common.delete')}
          </Button>
        </Group>
      </Modal>
    </>
  );
};

export default WebhookList;
