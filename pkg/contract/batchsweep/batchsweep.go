// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package batchsweep

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/event"
)

// Reference imports to suppress errors if they are not otherwise used.
var (
	_ = errors.New
	_ = big.NewInt
	_ = strings.NewReader
	_ = ethereum.NotFound
	_ = bind.Bind
	_ = common.Big1
	_ = types.BloomLookup
	_ = event.NewSubscription
	_ = abi.ConvertType
	_ = time.Tick
	_ = context.Background
)

// BatchSweepMetaData contains all meta data concerning the BatchSweep contract.
var BatchSweepMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[{\"name\":\"initialOwner\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"sweepTarget_\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"receive\",\"stateMutability\":\"payable\"},{\"type\":\"function\",\"name\":\"MAX_BATCH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"batchFuelNative\",\"inputs\":[{\"name\":\"tos\",\"type\":\"address[]\",\"internalType\":\"addresspayable[]\"},{\"name\":\"amounts\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"outputs\":[],\"stateMutability\":\"payable\"},{\"type\":\"function\",\"name\":\"batchSweepToken\",\"inputs\":[{\"name\":\"batchId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"froms\",\"type\":\"address[]\",\"internalType\":\"address[]\"},{\"name\":\"amounts\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"outputs\":[{\"name\":\"total\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"executedBatches\",\"inputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"operators\",\"inputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"owner\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"renounceOwnership\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"setOperator\",\"inputs\":[{\"name\":\"operator\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"allowed\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"setSweepTarget\",\"inputs\":[{\"name\":\"target\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"sweepTarget\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"transferOwnership\",\"inputs\":[{\"name\":\"newOwner\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"event\",\"name\":\"BatchFueled\",\"inputs\":[{\"name\":\"total\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"count\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"caller\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"BatchSwept\",\"inputs\":[{\"name\":\"batchId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"token\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"total\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"count\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"caller\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OperatorUpdated\",\"inputs\":[{\"name\":\"operator\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"allowed\",\"type\":\"bool\",\"indexed\":false,\"internalType\":\"bool\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OwnershipTransferred\",\"inputs\":[{\"name\":\"previousOwner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"newOwner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"SweepTargetUpdated\",\"inputs\":[{\"name\":\"previous\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"current\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"AlreadyExecuted\",\"inputs\":[{\"name\":\"batchId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]},{\"type\":\"error\",\"name\":\"EmptyBatch\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"LengthMismatch\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NativeTransferFailed\",\"inputs\":[{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"NotOperator\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"OwnableInvalidOwner\",\"inputs\":[{\"name\":\"owner\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"OwnableUnauthorizedAccount\",\"inputs\":[{\"name\":\"account\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"SafeERC20FailedOperation\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"TooMany\",\"inputs\":[{\"name\":\"count\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"ValueMismatch\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ZeroAddress\",\"inputs\":[]}]",
}

// BatchSweepABI is the input ABI used to generate the binding from.
// Deprecated: Use BatchSweepMetaData.ABI instead.
var BatchSweepABI = BatchSweepMetaData.ABI

// BatchSweep is an auto generated Go binding around an Ethereum contract.
type BatchSweep struct {
	BatchSweepCaller     // Read-only binding to the contract
	BatchSweepTransactor // Write-only binding to the contract
	BatchSweepFilterer   // Log filterer for contract events
}

// BatchSweepCaller is an auto generated read-only Go binding around an Ethereum contract.
type BatchSweepCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// BatchSweepTransactor is an auto generated write-only Go binding around an Ethereum contract.
type BatchSweepTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// BatchSweepFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type BatchSweepFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// BatchSweepSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type BatchSweepSession struct {
	Contract     *BatchSweep       // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// BatchSweepCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type BatchSweepCallerSession struct {
	Contract *BatchSweepCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts     // Call options to use throughout this session
}

// BatchSweepTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type BatchSweepTransactorSession struct {
	Contract     *BatchSweepTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts     // Transaction auth options to use throughout this session
}

// BatchSweepRaw is an auto generated low-level Go binding around an Ethereum contract.
type BatchSweepRaw struct {
	Contract *BatchSweep // Generic contract binding to access the raw methods on
}

// BatchSweepCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type BatchSweepCallerRaw struct {
	Contract *BatchSweepCaller // Generic read-only contract binding to access the raw methods on
}

// BatchSweepTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type BatchSweepTransactorRaw struct {
	Contract *BatchSweepTransactor // Generic write-only contract binding to access the raw methods on
}

// NewBatchSweep creates a new instance of BatchSweep, bound to a specific deployed contract.
func NewBatchSweep(address common.Address, backend bind.ContractBackend) (*BatchSweep, error) {
	contract, err := bindBatchSweep(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &BatchSweep{BatchSweepCaller: BatchSweepCaller{contract: contract}, BatchSweepTransactor: BatchSweepTransactor{contract: contract}, BatchSweepFilterer: BatchSweepFilterer{contract: contract}}, nil
}

// NewBatchSweepCaller creates a new read-only instance of BatchSweep, bound to a specific deployed contract.
func NewBatchSweepCaller(address common.Address, caller bind.ContractCaller) (*BatchSweepCaller, error) {
	contract, err := bindBatchSweep(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &BatchSweepCaller{contract: contract}, nil
}

// NewBatchSweepTransactor creates a new write-only instance of BatchSweep, bound to a specific deployed contract.
func NewBatchSweepTransactor(address common.Address, transactor bind.ContractTransactor) (*BatchSweepTransactor, error) {
	contract, err := bindBatchSweep(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &BatchSweepTransactor{contract: contract}, nil
}

// NewBatchSweepFilterer creates a new log filterer instance of BatchSweep, bound to a specific deployed contract.
func NewBatchSweepFilterer(address common.Address, filterer bind.ContractFilterer) (*BatchSweepFilterer, error) {
	contract, err := bindBatchSweep(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &BatchSweepFilterer{contract: contract}, nil
}

// bindBatchSweep binds a generic wrapper to an already deployed contract.
func bindBatchSweep(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := BatchSweepMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_BatchSweep *BatchSweepRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _BatchSweep.Contract.BatchSweepCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_BatchSweep *BatchSweepRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _BatchSweep.Contract.BatchSweepTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_BatchSweep *BatchSweepRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _BatchSweep.Contract.BatchSweepTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_BatchSweep *BatchSweepCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _BatchSweep.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_BatchSweep *BatchSweepTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _BatchSweep.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_BatchSweep *BatchSweepTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _BatchSweep.Contract.contract.Transact(opts, method, params...)
}

// MAXBATCH is a free data retrieval call binding the contract method 0x950bff9f.
//
// Solidity: function MAX_BATCH() view returns(uint256)
func (_BatchSweep *BatchSweepCaller) MAXBATCH(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _BatchSweep.contract.Call(opts, &out, "MAX_BATCH")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MAXBATCH is a free data retrieval call binding the contract method 0x950bff9f.
//
// Solidity: function MAX_BATCH() view returns(uint256)
func (_BatchSweep *BatchSweepSession) MAXBATCH() (*big.Int, error) {
	return _BatchSweep.Contract.MAXBATCH(&_BatchSweep.CallOpts)
}

// MAXBATCH is a free data retrieval call binding the contract method 0x950bff9f.
//
// Solidity: function MAX_BATCH() view returns(uint256)
func (_BatchSweep *BatchSweepCallerSession) MAXBATCH() (*big.Int, error) {
	return _BatchSweep.Contract.MAXBATCH(&_BatchSweep.CallOpts)
}

// ExecutedBatches is a free data retrieval call binding the contract method 0x691ac57d.
//
// Solidity: function executedBatches(bytes32 ) view returns(bool)
func (_BatchSweep *BatchSweepCaller) ExecutedBatches(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _BatchSweep.contract.Call(opts, &out, "executedBatches", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// ExecutedBatches is a free data retrieval call binding the contract method 0x691ac57d.
//
// Solidity: function executedBatches(bytes32 ) view returns(bool)
func (_BatchSweep *BatchSweepSession) ExecutedBatches(arg0 [32]byte) (bool, error) {
	return _BatchSweep.Contract.ExecutedBatches(&_BatchSweep.CallOpts, arg0)
}

// ExecutedBatches is a free data retrieval call binding the contract method 0x691ac57d.
//
// Solidity: function executedBatches(bytes32 ) view returns(bool)
func (_BatchSweep *BatchSweepCallerSession) ExecutedBatches(arg0 [32]byte) (bool, error) {
	return _BatchSweep.Contract.ExecutedBatches(&_BatchSweep.CallOpts, arg0)
}

// Operators is a free data retrieval call binding the contract method 0x13e7c9d8.
//
// Solidity: function operators(address ) view returns(bool)
func (_BatchSweep *BatchSweepCaller) Operators(opts *bind.CallOpts, arg0 common.Address) (bool, error) {
	var out []interface{}
	err := _BatchSweep.contract.Call(opts, &out, "operators", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// Operators is a free data retrieval call binding the contract method 0x13e7c9d8.
//
// Solidity: function operators(address ) view returns(bool)
func (_BatchSweep *BatchSweepSession) Operators(arg0 common.Address) (bool, error) {
	return _BatchSweep.Contract.Operators(&_BatchSweep.CallOpts, arg0)
}

// Operators is a free data retrieval call binding the contract method 0x13e7c9d8.
//
// Solidity: function operators(address ) view returns(bool)
func (_BatchSweep *BatchSweepCallerSession) Operators(arg0 common.Address) (bool, error) {
	return _BatchSweep.Contract.Operators(&_BatchSweep.CallOpts, arg0)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_BatchSweep *BatchSweepCaller) Owner(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _BatchSweep.contract.Call(opts, &out, "owner")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_BatchSweep *BatchSweepSession) Owner() (common.Address, error) {
	return _BatchSweep.Contract.Owner(&_BatchSweep.CallOpts)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_BatchSweep *BatchSweepCallerSession) Owner() (common.Address, error) {
	return _BatchSweep.Contract.Owner(&_BatchSweep.CallOpts)
}

// SweepTarget is a free data retrieval call binding the contract method 0xb1480e5c.
//
// Solidity: function sweepTarget() view returns(address)
func (_BatchSweep *BatchSweepCaller) SweepTarget(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _BatchSweep.contract.Call(opts, &out, "sweepTarget")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// SweepTarget is a free data retrieval call binding the contract method 0xb1480e5c.
//
// Solidity: function sweepTarget() view returns(address)
func (_BatchSweep *BatchSweepSession) SweepTarget() (common.Address, error) {
	return _BatchSweep.Contract.SweepTarget(&_BatchSweep.CallOpts)
}

// SweepTarget is a free data retrieval call binding the contract method 0xb1480e5c.
//
// Solidity: function sweepTarget() view returns(address)
func (_BatchSweep *BatchSweepCallerSession) SweepTarget() (common.Address, error) {
	return _BatchSweep.Contract.SweepTarget(&_BatchSweep.CallOpts)
}

// BatchFuelNative is a paid mutator transaction binding the contract method 0xe2e81568.
//
// Solidity: function batchFuelNative(address[] tos, uint256[] amounts) payable returns()
func (_BatchSweep *BatchSweepTransactor) BatchFuelNative(opts *bind.TransactOpts, tos []common.Address, amounts []*big.Int) (*types.Transaction, error) {
	return _BatchSweep.contract.Transact(opts, "batchFuelNative", tos, amounts)
}

// BatchFuelNative is a paid mutator transaction binding the contract method 0xe2e81568.
//
// Solidity: function batchFuelNative(address[] tos, uint256[] amounts) payable returns()
func (_BatchSweep *BatchSweepSession) BatchFuelNative(tos []common.Address, amounts []*big.Int) (*types.Transaction, error) {
	return _BatchSweep.Contract.BatchFuelNative(&_BatchSweep.TransactOpts, tos, amounts)
}

// BatchFuelNative is a paid mutator transaction binding the contract method 0xe2e81568.
//
// Solidity: function batchFuelNative(address[] tos, uint256[] amounts) payable returns()
func (_BatchSweep *BatchSweepTransactorSession) BatchFuelNative(tos []common.Address, amounts []*big.Int) (*types.Transaction, error) {
	return _BatchSweep.Contract.BatchFuelNative(&_BatchSweep.TransactOpts, tos, amounts)
}

// BatchSweepToken is a paid mutator transaction binding the contract method 0xf841843d.
//
// Solidity: function batchSweepToken(bytes32 batchId, address token, address[] froms, uint256[] amounts) returns(uint256 total)
func (_BatchSweep *BatchSweepTransactor) BatchSweepToken(opts *bind.TransactOpts, batchId [32]byte, token common.Address, froms []common.Address, amounts []*big.Int) (*types.Transaction, error) {
	return _BatchSweep.contract.Transact(opts, "batchSweepToken", batchId, token, froms, amounts)
}

// BatchSweepToken is a paid mutator transaction binding the contract method 0xf841843d.
//
// Solidity: function batchSweepToken(bytes32 batchId, address token, address[] froms, uint256[] amounts) returns(uint256 total)
func (_BatchSweep *BatchSweepSession) BatchSweepToken(batchId [32]byte, token common.Address, froms []common.Address, amounts []*big.Int) (*types.Transaction, error) {
	return _BatchSweep.Contract.BatchSweepToken(&_BatchSweep.TransactOpts, batchId, token, froms, amounts)
}

// BatchSweepToken is a paid mutator transaction binding the contract method 0xf841843d.
//
// Solidity: function batchSweepToken(bytes32 batchId, address token, address[] froms, uint256[] amounts) returns(uint256 total)
func (_BatchSweep *BatchSweepTransactorSession) BatchSweepToken(batchId [32]byte, token common.Address, froms []common.Address, amounts []*big.Int) (*types.Transaction, error) {
	return _BatchSweep.Contract.BatchSweepToken(&_BatchSweep.TransactOpts, batchId, token, froms, amounts)
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_BatchSweep *BatchSweepTransactor) RenounceOwnership(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _BatchSweep.contract.Transact(opts, "renounceOwnership")
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_BatchSweep *BatchSweepSession) RenounceOwnership() (*types.Transaction, error) {
	return _BatchSweep.Contract.RenounceOwnership(&_BatchSweep.TransactOpts)
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_BatchSweep *BatchSweepTransactorSession) RenounceOwnership() (*types.Transaction, error) {
	return _BatchSweep.Contract.RenounceOwnership(&_BatchSweep.TransactOpts)
}

// SetOperator is a paid mutator transaction binding the contract method 0x558a7297.
//
// Solidity: function setOperator(address operator, bool allowed) returns()
func (_BatchSweep *BatchSweepTransactor) SetOperator(opts *bind.TransactOpts, operator common.Address, allowed bool) (*types.Transaction, error) {
	return _BatchSweep.contract.Transact(opts, "setOperator", operator, allowed)
}

// SetOperator is a paid mutator transaction binding the contract method 0x558a7297.
//
// Solidity: function setOperator(address operator, bool allowed) returns()
func (_BatchSweep *BatchSweepSession) SetOperator(operator common.Address, allowed bool) (*types.Transaction, error) {
	return _BatchSweep.Contract.SetOperator(&_BatchSweep.TransactOpts, operator, allowed)
}

// SetOperator is a paid mutator transaction binding the contract method 0x558a7297.
//
// Solidity: function setOperator(address operator, bool allowed) returns()
func (_BatchSweep *BatchSweepTransactorSession) SetOperator(operator common.Address, allowed bool) (*types.Transaction, error) {
	return _BatchSweep.Contract.SetOperator(&_BatchSweep.TransactOpts, operator, allowed)
}

// SetSweepTarget is a paid mutator transaction binding the contract method 0xab20fb2e.
//
// Solidity: function setSweepTarget(address target) returns()
func (_BatchSweep *BatchSweepTransactor) SetSweepTarget(opts *bind.TransactOpts, target common.Address) (*types.Transaction, error) {
	return _BatchSweep.contract.Transact(opts, "setSweepTarget", target)
}

// SetSweepTarget is a paid mutator transaction binding the contract method 0xab20fb2e.
//
// Solidity: function setSweepTarget(address target) returns()
func (_BatchSweep *BatchSweepSession) SetSweepTarget(target common.Address) (*types.Transaction, error) {
	return _BatchSweep.Contract.SetSweepTarget(&_BatchSweep.TransactOpts, target)
}

// SetSweepTarget is a paid mutator transaction binding the contract method 0xab20fb2e.
//
// Solidity: function setSweepTarget(address target) returns()
func (_BatchSweep *BatchSweepTransactorSession) SetSweepTarget(target common.Address) (*types.Transaction, error) {
	return _BatchSweep.Contract.SetSweepTarget(&_BatchSweep.TransactOpts, target)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_BatchSweep *BatchSweepTransactor) TransferOwnership(opts *bind.TransactOpts, newOwner common.Address) (*types.Transaction, error) {
	return _BatchSweep.contract.Transact(opts, "transferOwnership", newOwner)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_BatchSweep *BatchSweepSession) TransferOwnership(newOwner common.Address) (*types.Transaction, error) {
	return _BatchSweep.Contract.TransferOwnership(&_BatchSweep.TransactOpts, newOwner)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_BatchSweep *BatchSweepTransactorSession) TransferOwnership(newOwner common.Address) (*types.Transaction, error) {
	return _BatchSweep.Contract.TransferOwnership(&_BatchSweep.TransactOpts, newOwner)
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_BatchSweep *BatchSweepTransactor) Receive(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _BatchSweep.contract.RawTransact(opts, nil) // calldata is disallowed for receive function
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_BatchSweep *BatchSweepSession) Receive() (*types.Transaction, error) {
	return _BatchSweep.Contract.Receive(&_BatchSweep.TransactOpts)
}

// Receive is a paid mutator transaction binding the contract receive function.
//
// Solidity: receive() payable returns()
func (_BatchSweep *BatchSweepTransactorSession) Receive() (*types.Transaction, error) {
	return _BatchSweep.Contract.Receive(&_BatchSweep.TransactOpts)
}

// BatchSweepBatchFueledIterator is returned from FilterBatchFueled and is used to iterate over the raw logs and unpacked data for BatchFueled events raised by the BatchSweep contract.
type BatchSweepBatchFueledIterator struct {
	Event *BatchSweepBatchFueled // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *BatchSweepBatchFueledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(BatchSweepBatchFueled)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(BatchSweepBatchFueled)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *BatchSweepBatchFueledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *BatchSweepBatchFueledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// BatchSweepBatchFueled represents a BatchFueled event raised by the BatchSweep contract.
type BatchSweepBatchFueled struct {
	Total  *big.Int
	Count  *big.Int
	Caller common.Address
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterBatchFueled is a free log retrieval operation binding the contract event 0x299af2f649236480d7e11a618c5c2317b24a62fe35b37a467719eebbb1dd7bc3.
//
// Solidity: event BatchFueled(uint256 total, uint256 count, address indexed caller)
func (_BatchSweep *BatchSweepFilterer) FilterBatchFueled(opts *bind.FilterOpts, caller []common.Address) (*BatchSweepBatchFueledIterator, error) {

	var callerRule []interface{}
	for _, callerItem := range caller {
		callerRule = append(callerRule, callerItem)
	}

	logs, sub, err := _BatchSweep.contract.FilterLogs(opts, "BatchFueled", callerRule)
	if err != nil {
		return nil, err
	}
	return &BatchSweepBatchFueledIterator{contract: _BatchSweep.contract, event: "BatchFueled", logs: logs, sub: sub}, nil
}

// WatchBatchFueled is a free log subscription operation binding the contract event 0x299af2f649236480d7e11a618c5c2317b24a62fe35b37a467719eebbb1dd7bc3.
//
// Solidity: event BatchFueled(uint256 total, uint256 count, address indexed caller)
func (_BatchSweep *BatchSweepFilterer) WatchBatchFueled(opts *bind.WatchOpts, sink chan<- *BatchSweepBatchFueled, caller []common.Address) (event.Subscription, error) {

	var callerRule []interface{}
	for _, callerItem := range caller {
		callerRule = append(callerRule, callerItem)
	}

	logs, sub, err := _BatchSweep.contract.WatchLogs(opts, "BatchFueled", callerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(BatchSweepBatchFueled)
				if err := _BatchSweep.contract.UnpackLog(event, "BatchFueled", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseBatchFueled is a log parse operation binding the contract event 0x299af2f649236480d7e11a618c5c2317b24a62fe35b37a467719eebbb1dd7bc3.
//
// Solidity: event BatchFueled(uint256 total, uint256 count, address indexed caller)
func (_BatchSweep *BatchSweepFilterer) ParseBatchFueled(log types.Log) (*BatchSweepBatchFueled, error) {
	event := new(BatchSweepBatchFueled)
	if err := _BatchSweep.contract.UnpackLog(event, "BatchFueled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// BatchSweepBatchSweptIterator is returned from FilterBatchSwept and is used to iterate over the raw logs and unpacked data for BatchSwept events raised by the BatchSweep contract.
type BatchSweepBatchSweptIterator struct {
	Event *BatchSweepBatchSwept // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *BatchSweepBatchSweptIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(BatchSweepBatchSwept)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(BatchSweepBatchSwept)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *BatchSweepBatchSweptIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *BatchSweepBatchSweptIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// BatchSweepBatchSwept represents a BatchSwept event raised by the BatchSweep contract.
type BatchSweepBatchSwept struct {
	BatchId [32]byte
	Token   common.Address
	Total   *big.Int
	Count   *big.Int
	Caller  common.Address
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterBatchSwept is a free log retrieval operation binding the contract event 0x84e3e80d1fb89a79315c340c994e4db8e9bd6e21e35a7418b78368c3f00a91cd.
//
// Solidity: event BatchSwept(bytes32 indexed batchId, address indexed token, uint256 total, uint256 count, address indexed caller)
func (_BatchSweep *BatchSweepFilterer) FilterBatchSwept(opts *bind.FilterOpts, batchId [][32]byte, token []common.Address, caller []common.Address) (*BatchSweepBatchSweptIterator, error) {

	var batchIdRule []interface{}
	for _, batchIdItem := range batchId {
		batchIdRule = append(batchIdRule, batchIdItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	var callerRule []interface{}
	for _, callerItem := range caller {
		callerRule = append(callerRule, callerItem)
	}

	logs, sub, err := _BatchSweep.contract.FilterLogs(opts, "BatchSwept", batchIdRule, tokenRule, callerRule)
	if err != nil {
		return nil, err
	}
	return &BatchSweepBatchSweptIterator{contract: _BatchSweep.contract, event: "BatchSwept", logs: logs, sub: sub}, nil
}

// WatchBatchSwept is a free log subscription operation binding the contract event 0x84e3e80d1fb89a79315c340c994e4db8e9bd6e21e35a7418b78368c3f00a91cd.
//
// Solidity: event BatchSwept(bytes32 indexed batchId, address indexed token, uint256 total, uint256 count, address indexed caller)
func (_BatchSweep *BatchSweepFilterer) WatchBatchSwept(opts *bind.WatchOpts, sink chan<- *BatchSweepBatchSwept, batchId [][32]byte, token []common.Address, caller []common.Address) (event.Subscription, error) {

	var batchIdRule []interface{}
	for _, batchIdItem := range batchId {
		batchIdRule = append(batchIdRule, batchIdItem)
	}
	var tokenRule []interface{}
	for _, tokenItem := range token {
		tokenRule = append(tokenRule, tokenItem)
	}

	var callerRule []interface{}
	for _, callerItem := range caller {
		callerRule = append(callerRule, callerItem)
	}

	logs, sub, err := _BatchSweep.contract.WatchLogs(opts, "BatchSwept", batchIdRule, tokenRule, callerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(BatchSweepBatchSwept)
				if err := _BatchSweep.contract.UnpackLog(event, "BatchSwept", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseBatchSwept is a log parse operation binding the contract event 0x84e3e80d1fb89a79315c340c994e4db8e9bd6e21e35a7418b78368c3f00a91cd.
//
// Solidity: event BatchSwept(bytes32 indexed batchId, address indexed token, uint256 total, uint256 count, address indexed caller)
func (_BatchSweep *BatchSweepFilterer) ParseBatchSwept(log types.Log) (*BatchSweepBatchSwept, error) {
	event := new(BatchSweepBatchSwept)
	if err := _BatchSweep.contract.UnpackLog(event, "BatchSwept", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// BatchSweepOperatorUpdatedIterator is returned from FilterOperatorUpdated and is used to iterate over the raw logs and unpacked data for OperatorUpdated events raised by the BatchSweep contract.
type BatchSweepOperatorUpdatedIterator struct {
	Event *BatchSweepOperatorUpdated // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *BatchSweepOperatorUpdatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(BatchSweepOperatorUpdated)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(BatchSweepOperatorUpdated)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *BatchSweepOperatorUpdatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *BatchSweepOperatorUpdatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// BatchSweepOperatorUpdated represents a OperatorUpdated event raised by the BatchSweep contract.
type BatchSweepOperatorUpdated struct {
	Operator common.Address
	Allowed  bool
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterOperatorUpdated is a free log retrieval operation binding the contract event 0x966c160e1c4dbc7df8d69af4ace01e9297c3cf016397b7914971f2fbfa32672d.
//
// Solidity: event OperatorUpdated(address indexed operator, bool allowed)
func (_BatchSweep *BatchSweepFilterer) FilterOperatorUpdated(opts *bind.FilterOpts, operator []common.Address) (*BatchSweepOperatorUpdatedIterator, error) {

	var operatorRule []interface{}
	for _, operatorItem := range operator {
		operatorRule = append(operatorRule, operatorItem)
	}

	logs, sub, err := _BatchSweep.contract.FilterLogs(opts, "OperatorUpdated", operatorRule)
	if err != nil {
		return nil, err
	}
	return &BatchSweepOperatorUpdatedIterator{contract: _BatchSweep.contract, event: "OperatorUpdated", logs: logs, sub: sub}, nil
}

// WatchOperatorUpdated is a free log subscription operation binding the contract event 0x966c160e1c4dbc7df8d69af4ace01e9297c3cf016397b7914971f2fbfa32672d.
//
// Solidity: event OperatorUpdated(address indexed operator, bool allowed)
func (_BatchSweep *BatchSweepFilterer) WatchOperatorUpdated(opts *bind.WatchOpts, sink chan<- *BatchSweepOperatorUpdated, operator []common.Address) (event.Subscription, error) {

	var operatorRule []interface{}
	for _, operatorItem := range operator {
		operatorRule = append(operatorRule, operatorItem)
	}

	logs, sub, err := _BatchSweep.contract.WatchLogs(opts, "OperatorUpdated", operatorRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(BatchSweepOperatorUpdated)
				if err := _BatchSweep.contract.UnpackLog(event, "OperatorUpdated", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseOperatorUpdated is a log parse operation binding the contract event 0x966c160e1c4dbc7df8d69af4ace01e9297c3cf016397b7914971f2fbfa32672d.
//
// Solidity: event OperatorUpdated(address indexed operator, bool allowed)
func (_BatchSweep *BatchSweepFilterer) ParseOperatorUpdated(log types.Log) (*BatchSweepOperatorUpdated, error) {
	event := new(BatchSweepOperatorUpdated)
	if err := _BatchSweep.contract.UnpackLog(event, "OperatorUpdated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// BatchSweepOwnershipTransferredIterator is returned from FilterOwnershipTransferred and is used to iterate over the raw logs and unpacked data for OwnershipTransferred events raised by the BatchSweep contract.
type BatchSweepOwnershipTransferredIterator struct {
	Event *BatchSweepOwnershipTransferred // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *BatchSweepOwnershipTransferredIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(BatchSweepOwnershipTransferred)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(BatchSweepOwnershipTransferred)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *BatchSweepOwnershipTransferredIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *BatchSweepOwnershipTransferredIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// BatchSweepOwnershipTransferred represents a OwnershipTransferred event raised by the BatchSweep contract.
type BatchSweepOwnershipTransferred struct {
	PreviousOwner common.Address
	NewOwner      common.Address
	Raw           types.Log // Blockchain specific contextual infos
}

// FilterOwnershipTransferred is a free log retrieval operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_BatchSweep *BatchSweepFilterer) FilterOwnershipTransferred(opts *bind.FilterOpts, previousOwner []common.Address, newOwner []common.Address) (*BatchSweepOwnershipTransferredIterator, error) {

	var previousOwnerRule []interface{}
	for _, previousOwnerItem := range previousOwner {
		previousOwnerRule = append(previousOwnerRule, previousOwnerItem)
	}
	var newOwnerRule []interface{}
	for _, newOwnerItem := range newOwner {
		newOwnerRule = append(newOwnerRule, newOwnerItem)
	}

	logs, sub, err := _BatchSweep.contract.FilterLogs(opts, "OwnershipTransferred", previousOwnerRule, newOwnerRule)
	if err != nil {
		return nil, err
	}
	return &BatchSweepOwnershipTransferredIterator{contract: _BatchSweep.contract, event: "OwnershipTransferred", logs: logs, sub: sub}, nil
}

// WatchOwnershipTransferred is a free log subscription operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_BatchSweep *BatchSweepFilterer) WatchOwnershipTransferred(opts *bind.WatchOpts, sink chan<- *BatchSweepOwnershipTransferred, previousOwner []common.Address, newOwner []common.Address) (event.Subscription, error) {

	var previousOwnerRule []interface{}
	for _, previousOwnerItem := range previousOwner {
		previousOwnerRule = append(previousOwnerRule, previousOwnerItem)
	}
	var newOwnerRule []interface{}
	for _, newOwnerItem := range newOwner {
		newOwnerRule = append(newOwnerRule, newOwnerItem)
	}

	logs, sub, err := _BatchSweep.contract.WatchLogs(opts, "OwnershipTransferred", previousOwnerRule, newOwnerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(BatchSweepOwnershipTransferred)
				if err := _BatchSweep.contract.UnpackLog(event, "OwnershipTransferred", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseOwnershipTransferred is a log parse operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_BatchSweep *BatchSweepFilterer) ParseOwnershipTransferred(log types.Log) (*BatchSweepOwnershipTransferred, error) {
	event := new(BatchSweepOwnershipTransferred)
	if err := _BatchSweep.contract.UnpackLog(event, "OwnershipTransferred", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// BatchSweepSweepTargetUpdatedIterator is returned from FilterSweepTargetUpdated and is used to iterate over the raw logs and unpacked data for SweepTargetUpdated events raised by the BatchSweep contract.
type BatchSweepSweepTargetUpdatedIterator struct {
	Event *BatchSweepSweepTargetUpdated // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *BatchSweepSweepTargetUpdatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(BatchSweepSweepTargetUpdated)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(BatchSweepSweepTargetUpdated)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *BatchSweepSweepTargetUpdatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *BatchSweepSweepTargetUpdatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// BatchSweepSweepTargetUpdated represents a SweepTargetUpdated event raised by the BatchSweep contract.
type BatchSweepSweepTargetUpdated struct {
	Previous common.Address
	Current  common.Address
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterSweepTargetUpdated is a free log retrieval operation binding the contract event 0x1809309edd170e7ccce533325bafeeca7848c5438285edaf04b3d40a376196f4.
//
// Solidity: event SweepTargetUpdated(address indexed previous, address indexed current)
func (_BatchSweep *BatchSweepFilterer) FilterSweepTargetUpdated(opts *bind.FilterOpts, previous []common.Address, current []common.Address) (*BatchSweepSweepTargetUpdatedIterator, error) {

	var previousRule []interface{}
	for _, previousItem := range previous {
		previousRule = append(previousRule, previousItem)
	}
	var currentRule []interface{}
	for _, currentItem := range current {
		currentRule = append(currentRule, currentItem)
	}

	logs, sub, err := _BatchSweep.contract.FilterLogs(opts, "SweepTargetUpdated", previousRule, currentRule)
	if err != nil {
		return nil, err
	}
	return &BatchSweepSweepTargetUpdatedIterator{contract: _BatchSweep.contract, event: "SweepTargetUpdated", logs: logs, sub: sub}, nil
}

// WatchSweepTargetUpdated is a free log subscription operation binding the contract event 0x1809309edd170e7ccce533325bafeeca7848c5438285edaf04b3d40a376196f4.
//
// Solidity: event SweepTargetUpdated(address indexed previous, address indexed current)
func (_BatchSweep *BatchSweepFilterer) WatchSweepTargetUpdated(opts *bind.WatchOpts, sink chan<- *BatchSweepSweepTargetUpdated, previous []common.Address, current []common.Address) (event.Subscription, error) {

	var previousRule []interface{}
	for _, previousItem := range previous {
		previousRule = append(previousRule, previousItem)
	}
	var currentRule []interface{}
	for _, currentItem := range current {
		currentRule = append(currentRule, currentItem)
	}

	logs, sub, err := _BatchSweep.contract.WatchLogs(opts, "SweepTargetUpdated", previousRule, currentRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(BatchSweepSweepTargetUpdated)
				if err := _BatchSweep.contract.UnpackLog(event, "SweepTargetUpdated", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseSweepTargetUpdated is a log parse operation binding the contract event 0x1809309edd170e7ccce533325bafeeca7848c5438285edaf04b3d40a376196f4.
//
// Solidity: event SweepTargetUpdated(address indexed previous, address indexed current)
func (_BatchSweep *BatchSweepFilterer) ParseSweepTargetUpdated(log types.Log) (*BatchSweepSweepTargetUpdated, error) {
	event := new(BatchSweepSweepTargetUpdated)
	if err := _BatchSweep.contract.UnpackLog(event, "SweepTargetUpdated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
