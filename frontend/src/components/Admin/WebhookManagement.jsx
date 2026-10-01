import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Center, Loader, Tabs, Title } from '@mantine/core';
import { IconLock, IconPlus } from '@tabler/icons-react';
import { useSite } from '../../context/SiteContext';
import { fetchWebhooks, fetchWebhookSource } from '../../services/webhookService';
import useApiError from '../../hooks/useApiError';
import WebhookList from './Webhooks/WebhookList';
import WebhookForm from './Webhooks/WebhookForm';
import WebhookLogs from './Webhooks/WebhookLogs';
import StatusToast from '../Common/StatusToast';
import classes from './Admin.module.css';

const WEBHOOK_TABS = {
  CONFIGURATIONS: 'configurations',
  LOGS: 'logs'
};

const BAD_REQUEST_STATUS = 400;

const FIXED_BY_CONFIGURATION = 'file';

const servesSite = (webhook, siteId) => {
  if (!webhook.readOnly) return webhook.siteId === siteId;
  return !webhook.siteIds?.length || webhook.siteIds.includes(siteId);
};

const WebhookManagement = () => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { currentSite, STARTER_SITE } = useSite();
  const [webhooks, setWebhooks] = useState([]);
  const [isFixedByConfiguration, setIsFixedByConfiguration] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [currentTab, setCurrentTab] = useState(WEBHOOK_TABS.CONFIGURATIONS);
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [selectedWebhook, setSelectedWebhook] = useState(null);
  const [notification, setNotification] = useState(null);
  const [refreshCount, setRefreshCount] = useState(0);

  useEffect(() => {
    const loadWebhooks = async () => {
      setIsLoading(true);
      try {
        await withErrorHandling(
          async () => {
            const [loadedWebhooks, source] = await Promise.all([fetchWebhooks(), fetchWebhookSource()]);
            setWebhooks(loadedWebhooks);
            setIsFixedByConfiguration(source?.source === FIXED_BY_CONFIGURATION);
          },
          { errorMessage: t('webhooks.unableToLoadWebhooks'), showError: true }
        );
      } finally {
        setIsLoading(false);
      }
    };
    loadWebhooks();
  }, [withErrorHandling, t, refreshCount]);

  const visibleWebhooks = useMemo(() => {
    if (!webhooks) return [];
    if (!currentSite || currentSite === STARTER_SITE) return webhooks;
    return webhooks.filter((webhook) => servesSite(webhook, currentSite.id));
  }, [webhooks, currentSite, STARTER_SITE]);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  const refreshWebhooks = () => setRefreshCount((count) => count + 1);

  const openForm = (webhook) => {
    setSelectedWebhook(webhook);
    setIsFormOpen(true);
  };

  const handleWebhookSaved = (webhook) => {
    setIsFormOpen(false);
    refreshWebhooks();
    if (webhook.status === BAD_REQUEST_STATUS) return;
    showNotification(
      webhook.id
        ? t('webhooks.webhookUpdatedSuccess', { name: webhook.name })
        : t('webhooks.webhookCreatedSuccess', { name: webhook.name })
    );
  };

  const handleWebhookDeleted = (webhookName) => {
    refreshWebhooks();
    showNotification(t('webhooks.webhookDeletedSuccess', { name: webhookName }));
  };

  return (
    <div>
      <div className={classes.sectionHeader}>
        <Title order={2} size="h3">
          {t('webhooks.title')}
        </Title>
        {!isFixedByConfiguration && (
          <Button leftSection={<IconPlus size={18} />} onClick={() => openForm(null)}>
            {t('webhooks.addWebhook')}
          </Button>
        )}
      </div>

      {isFixedByConfiguration && (
        <Alert variant="light" color="gray" icon={<IconLock size={18} />} mb="lg">
          {t('webhooks.fixedByConfiguration')}
        </Alert>
      )}

      <Tabs value={currentTab} onChange={(tab) => tab && setCurrentTab(tab)} keepMounted={false}>
        <Tabs.List grow mb="lg">
          <Tabs.Tab value={WEBHOOK_TABS.CONFIGURATIONS}>{t('webhooks.configurations')}</Tabs.Tab>
          <Tabs.Tab value={WEBHOOK_TABS.LOGS}>{t('webhooks.logs')}</Tabs.Tab>
        </Tabs.List>

        {isLoading ? (
          <Center py="xl">
            <Loader />
          </Center>
        ) : (
          <>
            <Tabs.Panel value={WEBHOOK_TABS.CONFIGURATIONS}>
              <WebhookList
                webhooks={visibleWebhooks}
                onEdit={openForm}
                onDeleted={handleWebhookDeleted}
                onShowNotification={showNotification}
                onSave={handleWebhookSaved}
              />
            </Tabs.Panel>
            <Tabs.Panel value={WEBHOOK_TABS.LOGS}>
              <WebhookLogs webhooks={visibleWebhooks} />
            </Tabs.Panel>
          </>
        )}
      </Tabs>

      <WebhookForm
        open={isFormOpen}
        onClose={() => setIsFormOpen(false)}
        webhook={selectedWebhook}
        onSaved={handleWebhookSaved}
      />

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default WebhookManagement;
