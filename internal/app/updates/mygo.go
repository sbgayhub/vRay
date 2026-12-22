package updates

import (
	"context"
	"errors"
	"fmt"

	"github.com/egoist/mygo"
)

type mygoUpdateBackend struct{}

// NewMyGO 返回 MyGO 的签名就地更新器适配器。
func NewMyGO() Backend { return mygoUpdateBackend{} }

func (mygoUpdateBackend) Enabled() bool { return mygo.Updater.Enabled() }

func (mygoUpdateBackend) Check(ctx context.Context) (*Release, error) {
	update, err := mygo.Updater.Check(ctx)
	if errors.Is(err, mygo.ErrUpdatesDisabled) {
		return nil, ErrUnavailable
	}
	if err != nil {
		return nil, err
	}
	if update == nil {
		return nil, nil
	}
	return &Release{
		Version: update.Version,
		Notes:   update.Notes,
		Date:    update.Date,
		handle:  update,
	}, nil
}

func (mygoUpdateBackend) Install(ctx context.Context, release *Release, progress func(downloaded, total int64)) error {
	if release == nil {
		return ErrUnavailable
	}
	update, ok := release.handle.(*mygo.Update)
	if !ok || update == nil {
		return fmt.Errorf("%w：缺少更新句柄", ErrUnavailable)
	}
	return update.Install(ctx, progress)
}

func (mygoUpdateBackend) Relaunch() { mygo.App.Relaunch() }
