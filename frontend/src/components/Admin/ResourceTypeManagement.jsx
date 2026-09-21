import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Button, Center, Group, Loader, Menu, Paper, Text, TextInput, Title } from '@mantine/core';
import { IconDotsVertical, IconPencil, IconPlus, IconSearch, IconTrash } from '@tabler/icons-react';
import {
  createResourceType,
  deleteResourceType,
  fetchResourceTypes,
  updateResourceType
} from '../../services/resourceTypeService';
import ResourceTypeForm from './ResourceTypeForm';
import StatusToast from '../Common/StatusToast';
import { getContrastTextColor } from '../../utils/colorUtils';
import useApiError from '../../hooks/useApiError';
import { useSite } from '../../context/SiteContext';
import classes from './Admin.module.css';

const matchesSearch = (resourceType, searchTerm) => {
  const wanted = searchTerm.toLowerCase();
  return (
    resourceType.name.toLowerCase().includes(wanted) ||
    Boolean(resourceType.description && resourceType.description.toLowerCase().includes(wanted))
  );
};

const ResourceTypeManagement = ({ openFormOnMount, resetOpenFormFlag }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { currentSite } = useSite();
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [selectedResourceType, setSelectedResourceType] = useState(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [notification, setNotification] = useState(null);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  useEffect(() => {
    const loadResourceTypes = async () => {
      setIsLoading(true);
      try {
        await withErrorHandling(
          async () => {
            setResourceTypes(await fetchResourceTypes(currentSite?.id ? { siteId: currentSite.id } : {}));
          },
          { errorMessage: t('errors.unableToLoadResourceTypes'), showError: true }
        );
      } finally {
        setIsLoading(false);
      }
    };
    loadResourceTypes();
  }, [withErrorHandling, t, currentSite]);

  useEffect(() => {
    if (!openFormOnMount) return;
    setSelectedResourceType(null);
    setIsFormOpen(true);
    resetOpenFormFlag();
  }, [openFormOnMount, resetOpenFormFlag]);

  const visibleResourceTypes = resourceTypes.filter((type) => searchTerm === '' || matchesSearch(type, searchTerm));

  const openForm = (resourceType) => {
    setSelectedResourceType(resourceType);
    setIsFormOpen(true);
  };

  const handleSaveResourceType = async (resourceTypeData) => {
    const isUpdate = Boolean(resourceTypeData.id);
    const savedResourceType = await withErrorHandling(
      () =>
        isUpdate
          ? updateResourceType(resourceTypeData.id, resourceTypeData)
          : createResourceType(resourceTypeData),
      {
        errorMessage: isUpdate
          ? t('resourceType.unableToUpdateResourceType', { name: resourceTypeData.name })
          : t('resourceType.unableToCreateResourceType', { name: resourceTypeData.name }),
        showError: true
      }
    );
    if (!savedResourceType) return;

    if (isUpdate) {
      setResourceTypes(resourceTypes.map((type) => (type.id === savedResourceType.id ? savedResourceType : type)));
      showNotification(t('resourceType.resourceTypeUpdatedSuccess', { name: savedResourceType.name }));
    } else {
      setResourceTypes([...resourceTypes, savedResourceType]);
      showNotification(t('resourceType.resourceTypeCreatedSuccess', { name: savedResourceType.name }));
    }
    setIsFormOpen(false);
  };

  const handleDeleteResourceType = async (resourceTypeId) => {
    const typeToDelete = resourceTypes.find((type) => type.id === resourceTypeId);
    const typeName = typeToDelete ? typeToDelete.name : t('resourceType.selected');
    const isConfirmed = window.confirm(
      `${t('resourceType.confirmDeleteResourceType')} "${typeName}"? ${t('resourceType.actionCannotBeUndone')}`
    );
    if (!isConfirmed) return;

    const response = await withErrorHandling(() => deleteResourceType(resourceTypeId), {
      errorMessage: t('resourceType.unableToDeleteResourceType', { name: typeName }),
      showError: true
    });

    if ((response && response.success === true) || response === true) {
      setResourceTypes(resourceTypes.filter((type) => type.id !== resourceTypeId));
      setIsFormOpen(false);
      showNotification(t('resourceType.resourceTypeDeletedSuccess', { name: typeName }));
    }
  };

  const renderResourceTypes = () => {
    if (isLoading) {
      return (
        <Center py="xl">
          <Loader />
        </Center>
      );
    }
    if (visibleResourceTypes.length === 0) {
      return (
        <Text c="dimmed" ta="center" py="xl">
          {t('resourceType.noResourceTypesFound')}
        </Text>
      );
    }
    return (
      <div className={classes.cardGrid}>
        {visibleResourceTypes.map((resourceType) => (
          <Paper key={resourceType.id} withBorder p="md">
            <Group justify="space-between" wrap="nowrap">
              <span
                className={classes.typeName}
                style={{ backgroundColor: resourceType.color, color: getContrastTextColor(resourceType.color) }}
              >
                {resourceType.name}
              </span>
              <Menu position="bottom-end">
                <Menu.Target>
                  <ActionIcon variant="subtle" color="gray" aria-label={t('resourceType.edit')}>
                    <IconDotsVertical size={18} />
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  <Menu.Item leftSection={<IconPencil size={16} />} onClick={() => openForm(resourceType)}>
                    {t('resourceType.edit')}
                  </Menu.Item>
                  <Menu.Item
                    color="red"
                    leftSection={<IconTrash size={16} />}
                    onClick={() => handleDeleteResourceType(resourceType.id)}
                  >
                    {t('resourceType.delete')}
                  </Menu.Item>
                </Menu.Dropdown>
              </Menu>
            </Group>

            {resourceType.description && (
              <Text size="sm" c="dimmed" mt="sm">
                {resourceType.description}
              </Text>
            )}

            <Group justify="space-between" mt="md" gap="xs">
              <Text size="xs" c="dimmed">
                {t('resourceType.id')} {resourceType.id}
              </Text>
              <Text size="xs" c="dimmed">
                {t('resourceType.color')} {resourceType.color}
              </Text>
              <Text size="xs" c="dimmed">
                {t('resourceType.site')} {resourceType.siteName}
              </Text>
            </Group>
          </Paper>
        ))}
      </div>
    );
  };

  return (
    <div>
      <div className={classes.sectionHeader}>
        <Title order={2} size="h3">
          {t('resourceType.title')}
        </Title>
        <Button leftSection={<IconPlus size={18} />} onClick={() => openForm(null)}>
          {t('resourceType.addType')}
        </Button>
      </div>

      <TextInput
        mb="lg"
        placeholder={t('resourceType.searchResourceTypes')}
        aria-label={t('resourceType.searchResourceTypes')}
        leftSection={<IconSearch size={16} />}
        value={searchTerm}
        onChange={(changeEvent) => setSearchTerm(changeEvent.currentTarget.value)}
      />

      {renderResourceTypes()}

      <ResourceTypeForm
        open={isFormOpen}
        onClose={() => setIsFormOpen(false)}
        resourceType={selectedResourceType}
        onSave={handleSaveResourceType}
        onDelete={handleDeleteResourceType}
      />

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default ResourceTypeManagement;
