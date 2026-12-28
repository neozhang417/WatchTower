package model

type Invalid string

func (e Invalid) Error() string { return string(e) }

type Missing string

func (e Missing) Error() string { return string(e) }

type Busy string

func (e Busy) Error() string { return string(e) }

type Failure string

func (e Failure) Error() string { return string(e) }

type Limit string

func (e Limit) Error() string { return string(e) }
