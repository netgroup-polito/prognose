import React from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Anchor, Group, Text, Tooltip } from '@mantine/core';
import { IconBrandGithub, IconBrandLinkedin, IconInfoCircle } from '@tabler/icons-react';
import packageInfo from '../../../package.json';
import classes from './Layout.module.css';

const DEVELOPER_LINKS = [
  { label: 'GitHub', href: 'https://github.com/giovannimirarchi420', Icon: IconBrandGithub },
  { label: 'LinkedIn', href: 'https://www.linkedin.com/in/giovanni-mirarchi/', Icon: IconBrandLinkedin }
];

const Footer = () => {
  const { t } = useTranslation();
  const currentYear = new Date().getFullYear();

  return (
    <footer className={classes.footer}>
      <div className={classes.footerInner}>
        <Text size="sm" c="dimmed">
          © {currentYear} {t('footer.title')} - v{packageInfo.version}
        </Text>

        <Group gap={4}>
          <Text size="sm" c="dimmed" mr={4}>
            {t('footer.developedBy')} Giovanni Mirarchi
          </Text>
          {DEVELOPER_LINKS.map(({ label, href, Icon }) => (
            <Tooltip key={label} label={label}>
              <ActionIcon
                component="a"
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={label}
                variant="subtle"
                color="gray"
              >
                <Icon size={18} />
              </ActionIcon>
            </Tooltip>
          ))}
        </Group>

        <Group gap="md">
          <Anchor href="#" size="sm" className={classes.footerLink}>
            {t('footer.privacyPolicy')}
          </Anchor>
          <Anchor href="#" size="sm" className={classes.footerLink}>
            {t('footer.termsOfService')}
          </Anchor>
          <Tooltip label={t('footer.systemInfo')}>
            <ActionIcon variant="subtle" color="gray" aria-label={t('footer.systemInfo')}>
              <IconInfoCircle size={18} />
            </ActionIcon>
          </Tooltip>
        </Group>
      </div>
    </footer>
  );
};

export default Footer;
