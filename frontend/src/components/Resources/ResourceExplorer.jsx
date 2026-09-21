import React, { useContext, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Title } from '@mantine/core';
import ResourceBrowser from './ResourceBrowser';
import ResourceDetailDrawer from './ResourceDetailDrawer';
import { fetchResources } from '../../services/resourceService';
import { fetchResourceTypes } from '../../services/resourceTypeService';
import { SiteContext } from '../../context/SiteContext';
import useApiError from '../../hooks/useApiError';
import { resolveTypeName } from '../../utils/resourceTypes';
import classes from './Resources.module.css';

const ResourceExplorer = () => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { currentSite } = useContext(SiteContext);
  const [resources, setResources] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [selectedResource, setSelectedResource] = useState(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);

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
  }, [withErrorHandling, t, currentSite]);

  const handleResourceSelect = (resource) => {
    setSelectedResource(resource);
    setIsDetailOpen(true);
  };

  return (
    <div className={classes.page}>
      <Title order={1} size="h2" mb="lg">
        {t('resourceExplorer.title')}
      </Title>

      <ResourceBrowser
        resources={resources}
        resourceTypes={resourceTypes}
        isLoading={isLoading}
        onResourceSelect={handleResourceSelect}
      />

      <ResourceDetailDrawer
        open={isDetailOpen}
        resource={selectedResource}
        resourceTypes={resourceTypes}
        allResources={resources}
        getResourceTypeName={(typeId) =>
          resolveTypeName({ typeId }, resourceTypes, t('resourceExplorer.unknownType'))
        }
        onClose={() => setIsDetailOpen(false)}
        onResourceSelect={handleResourceSelect}
      />
    </div>
  );
};

export default ResourceExplorer;
