package interfaces

import translatorreg "github.com/udit19199/relay/internal/translator/registry"

type TranslateRequestFunc = translatorreg.RequestTransform

type TranslateResponseFunc = translatorreg.ResponseStreamTransform

type TranslateResponseNonStreamFunc = translatorreg.ResponseNonStreamTransform

type TranslateResponse = translatorreg.ResponseTransform
