import React from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Menu, Tooltip } from '@mantine/core';
import { IconCheck } from '@tabler/icons-react';

const BritishFlag = () => (
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 60 30" width="22" height="16" aria-hidden="true">
    <clipPath id="british-flag-outline">
      <path d="M0 0v30h60V0z" />
    </clipPath>
    <clipPath id="british-flag-diagonals">
      <path d="M30 15h30v15zv15H0zH0V0zV0h30z" />
    </clipPath>
    <g clipPath="url(#british-flag-outline)">
      <path d="M0 0v30h60V0z" fill="#012169" />
      <path d="M0 0l60 30m0-30L0 30" stroke="#fff" strokeWidth="6" />
      <path d="M0 0l60 30m0-30L0 30" clipPath="url(#british-flag-diagonals)" stroke="#C8102E" strokeWidth="4" />
      <path d="M30 0v30M0 15h60" stroke="#fff" strokeWidth="10" />
      <path d="M30 0v30M0 15h60" stroke="#C8102E" strokeWidth="6" />
    </g>
  </svg>
);

const ItalianFlag = () => (
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 3 2" width="22" height="16" aria-hidden="true">
    <rect width="1" height="2" fill="#009246" />
    <rect width="1" height="2" x="1" fill="#fff" />
    <rect width="1" height="2" x="2" fill="#ce2b37" />
  </svg>
);

const LANGUAGES = [
  { code: 'en', labelKey: 'languageSelector.english', Flag: BritishFlag },
  { code: 'it', labelKey: 'languageSelector.italian', Flag: ItalianFlag }
];

const LanguageSelector = () => {
  const { t, i18n } = useTranslation();
  const currentLanguageCode = i18n.language?.startsWith('it') ? 'it' : 'en';
  const CurrentFlag = LANGUAGES.find((language) => language.code === currentLanguageCode).Flag;

  const changeLanguage = (code) => {
    i18n.changeLanguage(code);
    localStorage.setItem('i18nextLng', code);
  };

  return (
    <Menu position="bottom-end" width={180}>
      <Tooltip label={t('languageSelector.language')}>
        <Menu.Target>
          <ActionIcon variant="subtle" color="gray" size="lg" aria-label={t('languageSelector.language')}>
            <CurrentFlag />
          </ActionIcon>
        </Menu.Target>
      </Tooltip>

      <Menu.Dropdown>
        {LANGUAGES.map(({ code, labelKey, Flag }) => (
          <Menu.Item
            key={code}
            leftSection={<Flag />}
            rightSection={code === currentLanguageCode ? <IconCheck size={16} /> : null}
            onClick={() => changeLanguage(code)}
          >
            {t(labelKey)}
          </Menu.Item>
        ))}
      </Menu.Dropdown>
    </Menu>
  );
};

export default LanguageSelector;
