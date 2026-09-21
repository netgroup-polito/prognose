import React from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Menu, Text, Tooltip } from '@mantine/core';
import { IconBuilding, IconCheck, IconChevronDown } from '@tabler/icons-react';
import { useSite } from '../../context/SiteContext';

const SiteSelector = () => {
  const { t } = useTranslation();
  const { sites, currentSite, setCurrentSite, isGlobalAdmin, STARTER_SITE } = useSite();

  if (sites.length <= 1 && !isGlobalAdmin()) {
    return null;
  }

  const isAllSitesSelected = !currentSite || currentSite === STARTER_SITE;
  const selectedName = isAllSitesSelected ? t('siteSelector.allSites') : currentSite.name;
  const checkMark = <IconCheck size={16} />;

  return (
    <Menu position="bottom-end" width={260}>
      <Tooltip label={t('siteSelector.selectSite')}>
        <Menu.Target>
          <Button
            variant="subtle"
            color="gray"
            leftSection={<IconBuilding size={18} />}
            rightSection={<IconChevronDown size={14} />}
            maw={220}
          >
            <Text span inherit truncate="end">
              {selectedName}
            </Text>
          </Button>
        </Menu.Target>
      </Tooltip>

      <Menu.Dropdown>
        <Menu.Item
          rightSection={isAllSitesSelected ? checkMark : null}
          onClick={() => setCurrentSite(STARTER_SITE)}
        >
          {t('siteSelector.allSites')}
        </Menu.Item>
        {sites.map((site) => (
          <Menu.Item
            key={site.id}
            rightSection={currentSite?.id === site.id ? checkMark : null}
            onClick={() => setCurrentSite(site)}
          >
            <Text size="sm">{site.name}</Text>
            {site.description && (
              <Text size="xs" c="dimmed" truncate="end" maw={200}>
                {site.description}
              </Text>
            )}
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  );
};

export default SiteSelector;
