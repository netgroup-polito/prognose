import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Checkbox, Group, Modal, Stack, TextInput, Textarea, Tooltip } from '@mantine/core';
import { IconInfoCircle } from '@tabler/icons-react';
import { createSite, updateSite } from '../../services/siteService';
import useApiError from '../../hooks/useApiError';

const EMPTY_SITE = { name: '', description: '' };

const SiteForm = ({ open, onClose, site, onSave }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [formData, setFormData] = useState(EMPTY_SITE);
  const [errors, setErrors] = useState({});
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isPrivate, setIsPrivate] = useState(false);

  useEffect(() => {
    setErrors({});
    setFormData(
      site
        ? { id: site.id, name: site.name || '', description: site.description || '', isPrivate: false }
        : EMPTY_SITE
    );
  }, [site]);

  const updateField = (name, value) => {
    setFormData((previous) => ({ ...previous, [name]: value }));
    if (errors[name]) setErrors((previous) => ({ ...previous, [name]: undefined }));
  };

  const handleSubmit = async () => {
    if (!formData.name) {
      setErrors({ name: t('sites.nameRequired') });
      return;
    }
    setIsSubmitting(true);
    try {
      await withErrorHandling(
        async () => {
          const savedSite = formData.id
            ? await updateSite(formData.id, formData)
            : await createSite(formData, isPrivate);
          if (savedSite) onSave(savedSite);
        },
        {
          errorMessage: formData.id
            ? t('sites.unableToUpdateSite', { name: formData.name })
            : t('sites.unableToCreateSite', { name: formData.name }),
          showError: true
        }
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <Modal
      opened={open}
      onClose={onClose}
      size="lg"
      title={formData.id ? t('sites.editSite') : t('sites.newSite')}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <Stack gap="sm">
        <Group gap="xs">
          <Checkbox
            label={t('sites.privateSite')}
            checked={isPrivate}
            onChange={(changeEvent) => setIsPrivate(changeEvent.currentTarget.checked)}
          />
          <Tooltip label={t('sites.privateSiteInfo')} multiline maw={320} position="right">
            <IconInfoCircle size={18} color="var(--mantine-color-dimmed)" aria-label={t('sites.privateSiteInfo')} />
          </Tooltip>
        </Group>
        <TextInput
          label={t('sites.name')}
          required
          data-autofocus
          value={formData.name}
          onChange={(changeEvent) => updateField('name', changeEvent.currentTarget.value)}
          error={errors.name}
        />
        <Textarea
          label={t('sites.description')}
          autosize
          minRows={4}
          value={formData.description}
          onChange={(changeEvent) => updateField('description', changeEvent.currentTarget.value)}
        />
      </Stack>
      <Group justify="flex-end" gap="xs" mt="lg">
        <Button variant="default" onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button onClick={handleSubmit} loading={isSubmitting}>
          {formData.id ? t('common.update') : t('common.save')}
        </Button>
      </Group>
    </Modal>
  );
};

export default SiteForm;
