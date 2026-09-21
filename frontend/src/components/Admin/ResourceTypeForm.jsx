import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Button,
  ColorInput,
  Divider,
  Group,
  Modal,
  Paper,
  Select,
  Stack,
  Text,
  TextInput,
  Textarea,
  Tooltip
} from '@mantine/core';
import { IconArrowsShuffle, IconPlus, IconTrash } from '@tabler/icons-react';
import { getRandomColor } from '../../utils/colorUtils';
import { useSite } from '../../context/SiteContext';

const HEXADECIMAL_COLOR_PATTERN = /^#[0-9A-F]{6}$/i;

const readCustomParameters = (serialisedParameters) => {
  if (!serialisedParameters) return [];
  try {
    return JSON.parse(serialisedParameters);
  } catch (error) {
    return [];
  }
};

const ResourceTypeForm = ({ open, onClose, resourceType, onSave, onDelete }) => {
  const { t } = useTranslation();
  const { sites, currentSite, isGlobalAdmin, isSiteAdmin } = useSite();
  const preselectedSiteId = currentSite?.id ? String(currentSite.id) : '';
  const [formData, setFormData] = useState({
    name: '',
    description: '',
    color: getRandomColor(),
    siteId: '',
    customParameters: []
  });
  const [errors, setErrors] = useState({});
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    setErrors({});
    if (resourceType) {
      setFormData({
        id: resourceType.id,
        name: resourceType.name || '',
        description: resourceType.description || '',
        color: resourceType.color || getRandomColor(),
        siteId: resourceType.siteId ? String(resourceType.siteId) : '',
        customParameters: readCustomParameters(resourceType.customParameters)
      });
      return;
    }
    setFormData({
      name: '',
      description: '',
      color: getRandomColor(),
      siteId: preselectedSiteId,
      customParameters: []
    });
  }, [resourceType, preselectedSiteId]);

  const updateField = (name, value) => {
    setFormData((previous) => ({ ...previous, [name]: value ?? '' }));
    if (errors[name]) setErrors((previous) => ({ ...previous, [name]: undefined }));
  };

  const validateForm = () => {
    const newErrors = {};
    if (!formData.name) newErrors.name = t('resourceType.nameRequired');
    if (!HEXADECIMAL_COLOR_PATTERN.test(formData.color || '')) newErrors.color = t('resourceType.invalidColorCode');
    if (!formData.siteId) newErrors.siteId = t('resourceType.siteRequired');
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async () => {
    if (!validateForm()) return;
    setIsSubmitting(true);
    try {
      await onSave({
        ...formData,
        siteId: sites.find((site) => String(site.id) === formData.siteId)?.id ?? formData.siteId,
        customParameters: formData.customParameters.length > 0 ? JSON.stringify(formData.customParameters) : null
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const updateCustomParameters = (changeParameters) =>
    setFormData((previous) => ({ ...previous, customParameters: changeParameters(previous.customParameters) }));

  const addCustomParameter = () =>
    updateCustomParameters((parameters) => [...parameters, { label: '', required: false }]);

  const removeCustomParameter = (removedIndex) =>
    updateCustomParameters((parameters) => parameters.filter((parameter, index) => index !== removedIndex));

  const updateCustomParameter = (changedIndex, field, value) =>
    updateCustomParameters((parameters) =>
      parameters.map((parameter, index) => (index === changedIndex ? { ...parameter, [field]: value } : parameter))
    );

  const siteOptions = sites.map((site) => ({
    value: String(site.id),
    label: site.name,
    disabled: !isGlobalAdmin() && !isSiteAdmin(site.id)
  }));

  const requiredOptions = [
    { value: 'no', label: t('common.no') },
    { value: 'yes', label: t('common.yes') }
  ];

  return (
    <Modal
      opened={open}
      onClose={onClose}
      size="lg"
      title={formData.id ? t('resourceType.editResourceType') : t('resourceType.newResourceType')}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <Stack gap="sm">
        <TextInput
          label={t('resourceType.typeName')}
          required
          value={formData.name}
          onChange={(changeEvent) => updateField('name', changeEvent.currentTarget.value)}
          error={errors.name}
          data-autofocus
        />
        <Select
          label={t('resourceType.site')}
          placeholder={t('resourceType.selectSite')}
          required
          data={siteOptions}
          value={formData.siteId || null}
          onChange={(siteId) => updateField('siteId', siteId)}
          disabled={!isGlobalAdmin()}
          error={errors.siteId}
        />
        <Textarea
          label={t('resourceType.description')}
          autosize
          minRows={2}
          value={formData.description}
          onChange={(changeEvent) => updateField('description', changeEvent.currentTarget.value)}
        />
        <Group align="flex-end" gap="xs" wrap="nowrap">
          <ColorInput
            flex={1}
            label={t('resourceType.color')}
            required
            format="hex"
            value={formData.color}
            onChange={(color) => updateField('color', color.toUpperCase())}
            error={errors.color}
          />
          <Tooltip label={t('resourceType.random')}>
            <ActionIcon
              variant="default"
              size="input-md"
              aria-label={t('resourceType.random')}
              onClick={() => updateField('color', getRandomColor())}
            >
              <IconArrowsShuffle size={18} />
            </ActionIcon>
          </Tooltip>
        </Group>

        <Divider mt="md" label={t('resourceType.customParameters')} labelPosition="left" />
        <Text size="sm" c="dimmed">
          {t('resourceType.customParametersDescription')}
        </Text>

        {formData.customParameters.map((parameter, index) => (
          <Paper key={index} withBorder p="sm">
            <Group align="flex-end" gap="sm" wrap="nowrap">
              <TextInput
                flex={1}
                label={t('resourceType.parameterLabel')}
                required
                value={parameter.label}
                onChange={(changeEvent) => updateCustomParameter(index, 'label', changeEvent.currentTarget.value)}
              />
              <Select
                w={120}
                label={t('resourceType.required')}
                allowDeselect={false}
                data={requiredOptions}
                value={parameter.required ? 'yes' : 'no'}
                onChange={(choice) => updateCustomParameter(index, 'required', choice === 'yes')}
              />
              <ActionIcon
                variant="subtle"
                color="red"
                size="input-md"
                aria-label={t('common.delete')}
                onClick={() => removeCustomParameter(index)}
              >
                <IconTrash size={18} />
              </ActionIcon>
            </Group>
          </Paper>
        ))}

        <div>
          <Button variant="default" size="xs" leftSection={<IconPlus size={16} />} onClick={addCustomParameter}>
            {t('resourceType.addParameter')}
          </Button>
        </div>
      </Stack>

      <Group mt="lg" gap="xs">
        {formData.id && (
          <Button variant="subtle" color="red" onClick={() => onDelete(formData.id)} disabled={isSubmitting}>
            {t('resourceType.delete')}
          </Button>
        )}
        <Group gap="xs" ml="auto">
          <Button variant="default" onClick={onClose} disabled={isSubmitting}>
            {t('resourceType.cancel')}
          </Button>
          <Button onClick={handleSubmit} loading={isSubmitting}>
            {formData.id ? t('resourceType.update') : t('resourceType.confirm')}
          </Button>
        </Group>
      </Group>
    </Modal>
  );
};

export default ResourceTypeForm;
