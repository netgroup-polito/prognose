import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Button, Title, Tooltip } from '@mantine/core';
import { IconCategoryPlus, IconPlus } from '@tabler/icons-react';
import StatusToast from '../Common/StatusToast';
import ResourceBrowser from '../Resources/ResourceBrowser';
import ResourceActionsMenu from '../Resources/ResourceActionsMenu';
import ResourceForm from '../Resources/ResourceForm';
import {
  createResource,
  deleteResource,
  fetchResources,
  updateResource
} from '../../services/resourceService';
import { fetchResourceTypes } from '../../services/resourceTypeService';
import useApiError from '../../hooks/useApiError';
import { useSite } from '../../context/SiteContext';
import classes from './Admin.module.css';

const ResourceManagement = ({ onSwitchToResourceType }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [resources, setResources] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isResourceModalOpen, setIsResourceModalOpen] = useState(false);
  const [selectedResource, setSelectedResource] = useState(null);
  const [needsRefresh, setNeedsRefresh] = useState(false);
  const [notification, setNotification] = useState(null);
  const { currentSite, canManageSite } = useSite();

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  useEffect(() => {
    const loadData = async () => {
      setIsLoading(true);
      try {
        await withErrorHandling(async () => {
          const siteFilter = currentSite?.id ? { siteId: currentSite.id } : {};
          const [resourcesData, resourceTypesData] = await Promise.all([
            fetchResources(siteFilter),
            fetchResourceTypes(siteFilter)
          ]);
          setResources(Array.isArray(resourcesData) ? resourcesData : []);
          setResourceTypes(Array.isArray(resourceTypesData) ? resourceTypesData : []);
        }, {
          errorMessage: t('errors.unableToLoadResources'),
          showError: true
        });
      } finally {
        setIsLoading(false);
      }
    };

    loadData();
  }, [needsRefresh, withErrorHandling, t, currentSite]);

  const handleAddResource = () => {
    setSelectedResource(null);
    setIsResourceModalOpen(true);
  };

  const handleEditResource = (resource) => {
    setSelectedResource(resource);
    setIsResourceModalOpen(true);
  };

  const handleSelectResource = (resource) => {
    if (canManageSite(resource.siteId)) handleEditResource(resource);
  };

  const handleSaveResource = async (resourceData) => {
    const preparedData = {
      ...resourceData,
      status: typeof resourceData.status === 'string' ? resourceData.status : Number(resourceData.status),
      typeId: Number(resourceData.typeId)
    };

    const result = await withErrorHandling(async () => {
      if (preparedData.id) {
        const updatedResource = await updateResource(preparedData.id, preparedData);
        return { success: updatedResource.id, updated: true, resource: updatedResource };
      }
      const newResource = await createResource(preparedData);
      return { success: newResource.id, updated: false, resource: newResource };
    }, {
      errorMessage: preparedData.id
        ? t('resourceManagement.unableToUpdateResource', { name: preparedData.name })
        : t('resourceManagement.unableToCreateResource', { name: preparedData.name }),
      showError: true
    });

    if (result && result.success) {
      if (result.updated) {
        setResources(resources.map((resource) => (resource.id === result.resource.id ? result.resource : resource)));
        showNotification(t('resourceManagement.resourceUpdatedSuccess', { name: result.resource.name }));
      } else {
        setResources([...resources, result.resource]);
        showNotification(t('resourceManagement.resourceCreatedSuccess', { name: result.resource.name }));
      }
      setIsResourceModalOpen(false);
    }
  };

  const handleDeleteResource = async (resourceId) => {
    const resourceToDelete = resources.find((resource) => resource.id === resourceId);
    const resourceName = resourceToDelete ? resourceToDelete.name : t('resourceManagement.selected');
    const confirmed = window.confirm(
      t('resourceManagement.confirmDeleteResource', { name: resourceName }) + '\n' + t('resourceManagement.actionCannotBeUndone')
    );

    if (!confirmed) {
      return;
    }

    const response = await withErrorHandling(async () => deleteResource(resourceId), {
      errorMessage: t('resourceManagement.unableToDeleteResource', { name: resourceName }),
      showError: true
    });

    if (response && response.success) {
      setResources(resources.filter((resource) => resource.id !== resourceId));
      setIsResourceModalOpen(false);
      showNotification(t('resourceManagement.resourceDeletedSuccess', { name: resourceName }));
    }
  };

  const handleResourceHierarchyUpdated = () => {
    setNeedsRefresh((previous) => !previous);
    showNotification(t('resourceHierarchy.hierarchyUpdated'), 'success');
  };

  return (
    <div>
      <div className={classes.sectionHeader}>
        <Title order={2} size="h3">
          {t('resourceManagement.title')}
        </Title>
        <Button leftSection={<IconPlus size={18} />} onClick={handleAddResource}>
          {t('resourceManagement.addResource')}
        </Button>
      </div>

      <ResourceBrowser
        resources={resources}
        resourceTypes={resourceTypes}
        isLoading={isLoading}
        onResourceSelect={handleSelectResource}
        renderCardActions={(resource) =>
          canManageSite(resource.siteId) ? (
            <ResourceActionsMenu
              resourceName={resource.name}
              onEdit={() => handleEditResource(resource)}
              onDelete={() => handleDeleteResource(resource.id)}
            />
          ) : null
        }
        toolbarActions={
          <Tooltip label={t('resourceManagement.addNewType')}>
            <ActionIcon
              variant="default"
              size="input-md"
              aria-label={t('resourceManagement.addNewType')}
              onClick={onSwitchToResourceType}
            >
              <IconCategoryPlus size={18} />
            </ActionIcon>
          </Tooltip>
        }
        isAdminView
        onResourceHierarchyUpdated={handleResourceHierarchyUpdated}
      />

      <ResourceForm
        open={isResourceModalOpen}
        onClose={() => setIsResourceModalOpen(false)}
        resource={selectedResource}
        resourceTypes={resourceTypes}
        allResources={resources}
        onSave={handleSaveResource}
        onDelete={handleDeleteResource}
      />

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default ResourceManagement;
