import React from 'react';
import { useTranslation } from 'react-i18next';
import { Paper, Text, Title, UnstyledButton } from '@mantine/core';
import SpecLadder from './SpecLadder';
import SpecValues, { toSpecItems } from './SpecValues';
import AttachedDevices from './AttachedDevices';
import ResourceStatusBadge from './ResourceStatusBadge';
import { parseSpecs } from '../../utils/specParser';
import { getSpecRowsForType, resolveTypeName } from '../../utils/resourceTypes';
import { joinClassNames } from '../../utils/classNames';
import classes from './Resources.module.css';

const ResourceList = ({ resources, allResources, resourceTypes, onResourceSelect, renderActions }) => {
  const { t } = useTranslation();

  return (
    <div className={classes.cardGrid}>
      {resources.map((resource) => {
        const specs = parseSpecs(resource.specs);
        const typeName = resolveTypeName(resource, resourceTypes, t('resourceExplorer.unknownType'));
        const addresses = toSpecItems(specs.values.address);

        return (
          <Paper
            key={resource.id}
            withBorder
            radius="md"
            className={classes.card}
            onClick={() => onResourceSelect(resource)}
          >
            <div className={classes.cardBody}>
              <div className={classes.cardHeader}>
                <div className={classes.shrinkable}>
                  <UnstyledButton
                    className={classes.cardTitleButton}
                    onClick={(clickEvent) => {
                      clickEvent.stopPropagation();
                      onResourceSelect(resource);
                    }}
                  >
                    <Title order={3} size="h4" lineClamp={1}>
                      {resource.name}
                    </Title>
                  </UnstyledButton>
                  {addresses.length > 0 && (
                    <Text
                      component="div"
                      aria-label={`${t('resourceSpecs.address')} ${addresses.join(', ')}`}
                      className={joinClassNames(classes.cardAddress, classes.identifier, classes.wrapAnywhere)}
                    >
                      <SpecValues items={addresses} />
                    </Text>
                  )}
                </div>
                <ResourceStatusBadge status={resource.status} />
                {renderActions && renderActions(resource)}
              </div>

              <SpecLadder
                specs={specs}
                rows={getSpecRowsForType(typeName)}
                hiddenKeys={['address']}
                extraEntries={[
                  { id: 'location', label: t('resourceExplorer.location'), value: resource.location },
                  { id: 'site', label: t('resourceExplorer.site'), value: resource.siteName }
                ]}
              />
            </div>

            <AttachedDevices
              resource={resource}
              allResources={allResources}
              resourceTypes={resourceTypes}
              onSelect={onResourceSelect}
              className={classes.cardDevices}
            />
          </Paper>
        );
      })}
    </div>
  );
};

export default ResourceList;
