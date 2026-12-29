// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import type { Language } from './types';

interface ProviderLabels {
  region: string;
  credentials: string;
  signIn: string;
}

export const providerLabels: Record<Exclude<Language, 'vi'>, ProviderLabels> = {
  en: {
    region: 'derived from `aws_region`',
    credentials: '— (AWS credential chain)',
    signIn: 'not applicable (Sign in with ChatGPT)',
  },
  zh: {
    region: '由 `aws_region` 决定',
    credentials: '—（AWS 凭证链）',
    signIn: '不适用（Sign in with ChatGPT）',
  },
  ja: {
    region: '`aws_region` から決定',
    credentials: '—（AWS 認証情報チェーン）',
    signIn: '該当なし（Sign in with ChatGPT）',
  },
  ko: {
    region: '`aws_region`에서 결정',
    credentials: '— (AWS 자격 증명 체인)',
    signIn: '해당 없음 (Sign in with ChatGPT)',
  },
  ru: {
    region: 'определяется `aws_region`',
    credentials: '— (цепочка учётных данных AWS)',
    signIn: 'не применяется (Sign in with ChatGPT)',
  },
  tr: {
    region: '`aws_region` değerinden türetilir',
    credentials: '— (AWS kimlik bilgisi zinciri)',
    signIn: 'uygulanmaz (ChatGPT ile giriş)',
  },
  pt: {
    region: 'derivada de `aws_region`',
    credentials: '— (cadeia de credenciais da AWS)',
    signIn: 'não se aplica (Sign in with ChatGPT)',
  },
  id: {
    region: 'ditentukan oleh `aws_region`',
    credentials: '— (rantai kredensial AWS)',
    signIn: 'tidak berlaku (Masuk dengan ChatGPT)',
  },
};
