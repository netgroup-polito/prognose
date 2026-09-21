import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Group, Modal, Select, Stack, TextInput } from '@mantine/core';
import { useSite } from '../../context/SiteContext';

const STATUS_CODES = {
  ACTIVE: '0',
  MAINTENANCE: '1',
  UNAVAILABLE: '2'
};

const EMPTY_FORM = {
  name: '',
  typeId: '',
  specs: '',
  location: '',
  status: STATUS_CODES.ACTIVE,
  parentId: '',
  siteId: ''
};

const toOptionalString = (value) => (value === null || value === undefined || value === '' ? '' : String(value));

const toStatusCode = (status) => STATUS_CODES[status] ?? toOptionalString(status ?? STATUS_CODES.ACTIVE);

const ResourceForm = ({ open, onClose, resource, resourceTypes, allResources, onSave, onDelete }) => {
  const { t } = useTranslation();
  const { currentSite, STARTER_SITE, getManageableSites } = useSite();
  const manageableSites = getManageableSites();
  const preselectedSiteId = toOptionalString(
    currentSite === STARTER_SITE ? manageableSites[0]?.id : currentSite?.id
  );
  const [formData, setFormData] = useState(EMPTY_FORM);
  const [errors, setErrors] = useState({});
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    setErrors({});
    if (resource) {
      setFormData({
        id: resource.id,
        name: resource.name || '',
        typeId: toOptionalString(resource.typeId || resource.type),
        specs: resource.specs || '',
        location: resource.location || '',
        status: toStatusCode(resource.status),
        parentId: toOptionalString(resource.parentId),
        siteId: toOptionalString(resource.siteId)
      });
      return;
    }
    setFormData({ ...EMPTY_FORM, siteId: preselectedSiteId });
  }, [resource, preselectedSiteId]);

  const updateField = (name, value) => {
    setFormData((previous) => ({ ...previous, [name]: value ?? '' }));
    if (errors[name]) setErrors((previous) => ({ ...previous, [name]: undefined }));
  };

  const reachesVisitedAncestor = (ancestorId, visitedIds) => {
    if (!ancestorId) return false;
    if (visitedIds.has(String(ancestorId))) return true;
    const ancestor = allResources.find((candidate) => String(candidate.id) === String(ancestorId));
    return reachesVisitedAncestor(ancestor?.parentId, new Set([...visitedIds, String(ancestorId)]));
  };

  const createsCircularParent = () => reachesVisitedAncestor(formData.parentId, new Set([String(formData.id)]));

  const validateForm = () => {
    const newErrors = {};
    if (!formData.name) newErrors.name = t('resourceForm.nameRequired');
    if (!formData.typeId) newErrors.typeId = t('resourceForm.typeRequired');
    if (!formData.specs) newErrors.specs = t('resourceForm.specificationsRequired');
    if (!formData.location) newErrors.location = t('resourceForm.locationRequired');
    if (!formData.siteId) newErrors.siteId = t('resourceForm.siteRequired');
    if (formData.parentId && formData.id && createsCircularParent()) {
      newErrors.parentId = t('resourceForm.circularReference');
    }
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async () => {
    if (!validateForm()) return;
    setIsSubmitting(true);
    try {
      await onSave({
        ...formData,
        typeId: formData.typeId ? Number.parseInt(formData.typeId, 10) : null,
        status: Number.parseInt(formData.status, 10),
        parentId: formData.parentId ? Number.parseInt(formData.parentId, 10) : null,
        siteId: manageableSites.find((site) => String(site.id) === formData.siteId)?.id ?? formData.siteId
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const siteOptions = manageableSites.map((site) => ({ value: String(site.id), label: site.name }));

  const typeOptions = resourceTypes
    .filter((type) => String(type.siteId) === formData.siteId)
    .map((type) => ({ value: String(type.id), label: type.name }));

  const parentOptions = formData.siteId
    ? allResources
        .filter(
          (candidate) => candidate.id !== formData.id && String(candidate.siteId) === formData.siteId
        )
        .map((candidate) => ({ value: String(candidate.id), label: candidate.name }))
    : [];

  const statusOptions = [
    { value: STATUS_CODES.ACTIVE, label: t('resourceForm.active') },
    { value: STATUS_CODES.MAINTENANCE, label: t('resourceForm.maintenance') },
    { value: STATUS_CODES.UNAVAILABLE, label: t('resourceForm.unavailable') }
  ];

  return (
    <Modal
      opened={open}
      onClose={onClose}
      size="lg"
      title={formData.id ? t('resourceForm.editResource') : t('resourceForm.newResource')}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <Stack gap="sm">
        <TextInput
          label={t('resourceForm.resourceName')}
          required
          value={formData.name}
          onChange={(changeEvent) => updateField('name', changeEvent.currentTarget.value)}
          error={errors.name}
          data-autofocus
        />
        <Select
          label={t('resourceForm.site')}
          placeholder={t('resourceForm.selectSite')}
          required
          data={siteOptions}
          value={formData.siteId || null}
          onChange={(siteId) => updateField('siteId', siteId)}
          disabled={manageableSites.length <= 1}
          error={errors.siteId}
        />
        <Select
          label={t('resourceForm.resourceType')}
          placeholder={t('resourceForm.selectType')}
          required
          data={typeOptions}
          value={formData.typeId || null}
          onChange={(typeId) => updateField('typeId', typeId)}
          error={errors.typeId}
        />
        <TextInput
          label={t('resourceForm.specifications')}
          required
          value={formData.specs}
          onChange={(changeEvent) => updateField('specs', changeEvent.currentTarget.value)}
          error={errors.specs}
        />
        <TextInput
          label={t('resourceForm.location')}
          required
          value={formData.location}
          onChange={(changeEvent) => updateField('location', changeEvent.currentTarget.value)}
          error={errors.location}
        />
        <Select
          label={t('resourceForm.status')}
          required
          allowDeselect={false}
          data={statusOptions}
          value={formData.status}
          onChange={(status) => updateField('status', status)}
        />
        <Select
          label={t('resourceForm.parentResource')}
          placeholder={t('resourceForm.noParent')}
          searchable
          clearable
          data={parentOptions}
          value={formData.parentId || null}
          onChange={(parentId) => updateField('parentId', parentId)}
          description={errors.parentId ? null : t('resourceForm.parentResourceHelp')}
          error={errors.parentId}
        />
      </Stack>

      <Group mt="lg" gap="xs">
        {formData.id && (
          <Button variant="subtle" color="red" onClick={() => onDelete(formData.id)} disabled={isSubmitting}>
            {t('resourceForm.delete')}
          </Button>
        )}
        <Group gap="xs" ml="auto">
          <Button variant="default" onClick={onClose} disabled={isSubmitting}>
            {t('resourceForm.cancel')}
          </Button>
          <Button onClick={handleSubmit} loading={isSubmitting}>
            {formData.id ? t('resourceForm.update') : t('resourceForm.confirm')}
          </Button>
        </Group>
      </Group>
    </Modal>
  );
};

export default ResourceForm;
