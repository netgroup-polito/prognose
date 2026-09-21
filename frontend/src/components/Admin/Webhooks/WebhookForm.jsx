import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Alert,
  Button,
  Checkbox,
  CopyButton,
  Divider,
  Group,
  Modal,
  NumberInput,
  Paper,
  Radio,
  Select,
  Stack,
  Switch,
  Text,
  TextInput,
  Title,
  Tooltip
} from '@mantine/core';
import { IconAlertTriangle, IconCheck, IconCopy, IconInfoCircle } from '@tabler/icons-react';
import { useSite } from '../../../context/SiteContext';
import { WebhookEventTypes, defaultWebhookConfig } from '../../../models/webhook';
import { createWebhook, updateWebhook } from '../../../services/webhookService';
import { fetchResources } from '../../../services/resourceService';
import { fetchResourceTypes } from '../../../services/resourceTypeService';
import useApiError from '../../../hooks/useApiError';
import classes from '../Admin.module.css';

const COPIED_FEEDBACK_MILLISECONDS = 2000;

const RESOURCE_SCOPES = {
  ALL: 'all',
  RESOURCE: 'resource',
  RESOURCE_TYPE: 'resourceType'
};

const EVENT_TYPE_OPTIONS = [
  { value: WebhookEventTypes.ALL, labelKey: 'webhooks.allEvents' },
  { value: WebhookEventTypes.EVENT_CREATED, labelKey: 'webhooks.eventCreated' },
  { value: WebhookEventTypes.EVENT_UPDATED, labelKey: 'webhooks.eventUpdated' },
  { value: WebhookEventTypes.EVENT_DELETED, labelKey: 'webhooks.eventDeleted' },
  { value: WebhookEventTypes.EVENT_START, labelKey: 'webhooks.eventStart' },
  { value: WebhookEventTypes.EVENT_END, labelKey: 'webhooks.eventEnd' },
  { value: WebhookEventTypes.RESOURCE_CREATED, labelKey: 'webhooks.resourceCreated' },
  { value: WebhookEventTypes.RESOURCE_UPDATED, labelKey: 'webhooks.resourceUpdated' },
  { value: WebhookEventTypes.RESOURCE_STATUS_CHANGED, labelKey: 'webhooks.resourceStatusChanged' },
  { value: WebhookEventTypes.RESOURCE_DELETED, labelKey: 'webhooks.resourceDeleted' }
];

const CLEARED_RESOURCE_SELECTION = {
  resourceId: null,
  resourceName: null,
  resourceTypeId: null,
  resourceTypeName: null
};

const describeResourceScope = (webhook) => {
  if (webhook.resourceId) return RESOURCE_SCOPES.RESOURCE;
  if (webhook.resourceTypeId) return RESOURCE_SCOPES.RESOURCE_TYPE;
  return RESOURCE_SCOPES.ALL;
};

const findById = (items, stringId) => items.find((item) => String(item.id) === stringId);

const toSelectValue = (id) => (id === null || id === undefined || id === '' ? null : String(id));

const buildWebhookPayload = (formData) => {
  const { resourceSelectionType, ...webhookData } = formData;
  if (resourceSelectionType === RESOURCE_SCOPES.ALL) {
    const { resourceId, resourceName, resourceTypeId, resourceTypeName, includeSubResources, ...rest } = webhookData;
    return rest;
  }
  if (resourceSelectionType === RESOURCE_SCOPES.RESOURCE) {
    const { resourceTypeId, resourceTypeName, ...rest } = webhookData;
    return rest;
  }
  const { resourceId, resourceName, ...rest } = webhookData;
  return rest;
};

const ClientSecretDialog = ({ secret, onClose }) => {
  const { t } = useTranslation();

  return (
    <Modal
      opened={Boolean(secret)}
      onClose={onClose}
      size="lg"
      title={<Title order={2} size="h4">{t('webhooks.clientSecretTitle')}</Title>}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <Stack gap="md">
        <Alert color="yellow" icon={<IconAlertTriangle size={18} />}>
          <Text size="sm" fw={600}>
            {t('webhooks.clientSecretWarning')}
          </Text>
        </Alert>
        <Text size="sm">{t('webhooks.clientSecretDescription')}</Text>
        <Paper withBorder p="sm">
          <Group justify="space-between" wrap="nowrap">
            <Text className={classes.monospace}>{secret}</Text>
            <CopyButton value={secret || ''} timeout={COPIED_FEEDBACK_MILLISECONDS}>
              {({ copied, copy }) => (
                <Tooltip label={copied ? t('webhooks.copied') : t('webhooks.copy')}>
                  <ActionIcon
                    variant="subtle"
                    color={copied ? 'teal' : 'gray'}
                    aria-label={t('webhooks.copy')}
                    onClick={copy}
                  >
                    {copied ? <IconCheck size={18} /> : <IconCopy size={18} />}
                  </ActionIcon>
                </Tooltip>
              )}
            </CopyButton>
          </Group>
        </Paper>
        <Alert color="blue" variant="light">
          {t('webhooks.clientSecretUsage')}
        </Alert>
        <Group justify="flex-end">
          <Button onClick={onClose}>{t('common.close')}</Button>
        </Group>
      </Stack>
    </Modal>
  );
};

const WebhookForm = ({ open, onClose, webhook, onSaved }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { sites, currentSite, STARTER_SITE } = useSite();
  const preselectedSiteId = currentSite && currentSite !== STARTER_SITE ? currentSite.id : '';
  const [formData, setFormData] = useState({ ...defaultWebhookConfig, resourceSelectionType: RESOURCE_SCOPES.ALL });
  const [errors, setErrors] = useState({});
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [resources, setResources] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isLoadingResources, setIsLoadingResources] = useState(false);
  const [clientSecret, setClientSecret] = useState(null);

  useEffect(() => {
    if (!open || !formData.siteId) {
      setResources([]);
      setResourceTypes([]);
      return;
    }
    const loadResourcesOfSite = async () => {
      setIsLoadingResources(true);
      try {
        await withErrorHandling(
          async () => {
            const [resourcesData, resourceTypesData] = await Promise.all([
              fetchResources({ siteId: formData.siteId }),
              fetchResourceTypes({ siteId: formData.siteId })
            ]);
            setResources(resourcesData || []);
            setResourceTypes(resourceTypesData || []);
          },
          { errorMessage: t('webhooks.unableToLoadResourceData'), showError: true }
        );
      } finally {
        setIsLoadingResources(false);
      }
    };
    loadResourcesOfSite();
  }, [open, withErrorHandling, t, formData.siteId]);

  useEffect(() => {
    setErrors({});
    setFormData(
      webhook
        ? { ...webhook, resourceSelectionType: describeResourceScope(webhook) }
        : { ...defaultWebhookConfig, resourceSelectionType: RESOURCE_SCOPES.ALL, siteId: preselectedSiteId }
    );
  }, [webhook, preselectedSiteId]);

  const updateFields = (changes) => {
    setFormData((previous) => ({ ...previous, ...changes }));
    const changedWithError = Object.keys(changes).filter((name) => errors[name]);
    if (changedWithError.length > 0) {
      setErrors((previous) => ({ ...previous, ...Object.fromEntries(changedWithError.map((name) => [name, undefined])) }));
    }
  };

  const validateForm = () => {
    const newErrors = {};
    if (!formData.name) newErrors.name = t('webhooks.nameRequired');
    if (!formData.url) {
      newErrors.url = t('webhooks.urlRequired');
    } else if (!URL.canParse(formData.url)) {
      newErrors.url = t('webhooks.invalidUrl');
    }
    if (!formData.eventType) newErrors.eventType = t('webhooks.eventTypeRequired');
    if (!formData.siteId) newErrors.siteId = t('webhooks.siteRequired');
    if (formData.resourceSelectionType === RESOURCE_SCOPES.RESOURCE && !formData.resourceId) {
      newErrors.resourceId = t('webhooks.resourceRequired');
    }
    if (formData.resourceSelectionType === RESOURCE_SCOPES.RESOURCE_TYPE && !formData.resourceTypeId) {
      newErrors.resourceTypeId = t('webhooks.resourceTypeRequired');
    }
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async () => {
    if (!validateForm()) return;
    setIsSubmitting(true);
    try {
      await withErrorHandling(
        async () => {
          const webhookData = buildWebhookPayload(formData);
          if (formData.id) {
            onSaved(await updateWebhook(formData.id, webhookData));
            return;
          }
          const created = await createWebhook(webhookData);
          if (created && created.clientSecret) setClientSecret(created.clientSecret);
          onSaved(created);
        },
        {
          errorMessage: formData.id ? t('webhooks.updateFailed') : t('webhooks.creationFailed'),
          showError: true
        }
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  const loadingOrEmptyMessage = (emptyKey) => (isLoadingResources ? t('common.loading') : t(emptyKey));

  const renderResourceChoice = () => {
    if (formData.resourceSelectionType === RESOURCE_SCOPES.ALL) return null;
    if (!formData.siteId) {
      return (
        <Alert color="blue" variant="light">
          {t('webhooks.selectSiteFirst')}
        </Alert>
      );
    }
    if (formData.resourceSelectionType === RESOURCE_SCOPES.RESOURCE) {
      return (
        <Stack gap="xs">
          <Select
            label={t('webhooks.selectResource')}
            placeholder={t('webhooks.pleaseSelectResource')}
            required
            searchable
            data={resources.map((resource) => ({
              value: String(resource.id),
              label: `${resource.name} - ${resource.specs}`
            }))}
            value={toSelectValue(formData.resourceId)}
            onChange={(resourceId) => {
              const resource = findById(resources, resourceId);
              updateFields({ resourceId: resource?.id ?? null, resourceName: resource?.name ?? null });
            }}
            nothingFoundMessage={loadingOrEmptyMessage('webhooks.noResourcesFound')}
            error={errors.resourceId}
          />
          {formData.resourceId && (
            <Checkbox
              label={t('webhooks.includeSubResources')}
              checked={Boolean(formData.includeSubResources)}
              onChange={(changeEvent) => updateFields({ includeSubResources: changeEvent.currentTarget.checked })}
            />
          )}
        </Stack>
      );
    }
    return (
      <Select
        label={t('webhooks.selectResourceType')}
        placeholder={t('webhooks.pleaseSelectResourceType')}
        required
        data={resourceTypes.map((type) => ({ value: String(type.id), label: type.name }))}
        value={toSelectValue(formData.resourceTypeId)}
        onChange={(resourceTypeId) => {
          const resourceType = findById(resourceTypes, resourceTypeId);
          updateFields({ resourceTypeId: resourceType?.id ?? null, resourceTypeName: resourceType?.name ?? null });
        }}
        nothingFoundMessage={loadingOrEmptyMessage('webhooks.noResourceTypesFound')}
        error={errors.resourceTypeId}
      />
    );
  };

  return (
    <>
      <Modal
        opened={open}
        onClose={onClose}
        size="xl"
        title={formData.id ? t('webhooks.editWebhook') : t('webhooks.newWebhook')}
        closeButtonProps={{ 'aria-label': t('common.close') }}
      >
        <Stack gap="lg">
          <Stack gap="sm">
            <Text fw={600}>{t('webhooks.basicInformation')}</Text>
            <TextInput
              label={t('webhooks.name')}
              required
              value={formData.name}
              onChange={(changeEvent) => updateFields({ name: changeEvent.currentTarget.value })}
              error={errors.name}
              data-autofocus
            />
            <TextInput
              label={t('webhooks.url')}
              description={errors.url ? null : t('webhooks.urlHelp')}
              required
              placeholder="https://example.com/webhook"
              value={formData.url}
              onChange={(changeEvent) => updateFields({ url: changeEvent.currentTarget.value })}
              error={errors.url}
            />
            <Select
              label={t('webhooks.eventType')}
              required
              allowDeselect={false}
              data={EVENT_TYPE_OPTIONS.map(({ value, labelKey }) => ({ value, label: t(labelKey) }))}
              value={formData.eventType || null}
              onChange={(eventType) => updateFields({ eventType })}
              error={errors.eventType}
            />
            <Select
              label={t('webhooks.site')}
              placeholder={t('webhooks.selectSite')}
              required
              data={sites.map((site) => ({ value: String(site.id), label: site.name }))}
              value={toSelectValue(formData.siteId)}
              onChange={(siteId) =>
                updateFields({ siteId: findById(sites, siteId)?.id ?? '', ...CLEARED_RESOURCE_SELECTION })
              }
              error={errors.siteId}
            />
          </Stack>

          <Divider />

          <Stack gap="sm">
            <Text fw={600}>{t('webhooks.resourceSelection')}</Text>
            <Radio.Group
              label={t('webhooks.selectResourceScope')}
              value={formData.resourceSelectionType}
              onChange={(resourceSelectionType) =>
                updateFields({ resourceSelectionType, ...CLEARED_RESOURCE_SELECTION })
              }
            >
              <Stack gap="xs" mt="xs">
                <Radio value={RESOURCE_SCOPES.ALL} label={t('webhooks.allResources')} />
                <Radio
                  value={RESOURCE_SCOPES.RESOURCE}
                  label={t('webhooks.specificResource')}
                  disabled={!formData.siteId}
                />
                <Radio
                  value={RESOURCE_SCOPES.RESOURCE_TYPE}
                  label={t('webhooks.resourcesByType')}
                  disabled={!formData.siteId}
                />
              </Stack>
            </Radio.Group>
            {renderResourceChoice()}
          </Stack>

          <Divider />

          <Stack gap="sm">
            <Text fw={600}>{t('webhooks.advancedConfiguration')}</Text>
            <NumberInput
              label={t('webhooks.maxRetries')}
              description={t('webhooks.maxRetriesHelp')}
              min={0}
              max={10}
              value={formData.maxRetries}
              onChange={(maxRetries) => updateFields({ maxRetries })}
            />
            <NumberInput
              label={t('webhooks.retryDelaySeconds')}
              description={t('webhooks.retryDelayHelp')}
              min={10}
              max={3600}
              value={formData.retryDelaySeconds}
              onChange={(retryDelaySeconds) => updateFields({ retryDelaySeconds })}
            />
            <Switch
              label={t('webhooks.enabled')}
              checked={Boolean(formData.enabled)}
              onChange={(changeEvent) => updateFields({ enabled: changeEvent.currentTarget.checked })}
            />
          </Stack>

          <Alert color="blue" variant="light" icon={<IconInfoCircle size={18} />}>
            {t('webhooks.secretGeneratedByServer')}
          </Alert>

          <Group justify="flex-end" gap="xs">
            <Button variant="default" onClick={onClose} disabled={isSubmitting}>
              {t('common.cancel')}
            </Button>
            <Button onClick={handleSubmit} loading={isSubmitting}>
              {formData.id ? t('common.update') : t('common.create')}
            </Button>
          </Group>
        </Stack>
      </Modal>

      <ClientSecretDialog secret={clientSecret} onClose={() => setClientSecret(null)} />
    </>
  );
};

export default WebhookForm;
